package helpers

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
)

// CodeCatcher is a response writer that detects as soon as possible
// whether the response is a code within the ranges of codes it watches for.
// If it is, it simply drops the data from the response.
// Otherwise, it forwards it directly to the original client (its responseWriter) without any buffering.
type CodeCatcher struct {
	headerMap          http.Header
	code               int
	httpCodeRanges     HTTPCodeRanges
	caughtFilteredCode bool
	caughtFilteredBody bool
	responseWriter     http.ResponseWriter
	headersSent        bool
	emptyOnly          bool
	log                func(message string)
}

// NewCodeCatcher creates a new CodeCatcher.
func NewCodeCatcher(rw http.ResponseWriter, httpCodeRanges HTTPCodeRanges, emptyOnly bool, log func(message string)) *CodeCatcher {
	return &CodeCatcher{
		headerMap:      make(http.Header),
		code:           http.StatusOK, // If backend does not call WriteHeader on us, we consider it's a 200.
		responseWriter: rw,
		httpCodeRanges: httpCodeRanges,
		emptyOnly:      emptyOnly,
		log:            log,

		caughtFilteredCode: false,
		caughtFilteredBody: false,
		headersSent:        false,
	}
}

// Header gets the captured headers.
func (cc *CodeCatcher) Header() http.Header {
	if cc.headersSent {
		return cc.responseWriter.Header()
	}

	if cc.headerMap == nil {
		cc.headerMap = make(http.Header)
	}

	return cc.headerMap
}

// GetCode gets the captured status code.
func (cc *CodeCatcher) GetCode() int {
	return cc.code
}

// IsFilteredCode returns whether the codeCatcher received a response code among the ones it is watching,
// and for which the response should be deferred to the error handler.
func (cc *CodeCatcher) IsFilteredCode() bool {
	return cc.caughtFilteredCode
}

// HasBody tells if the response has a body.
func (cc *CodeCatcher) HasBody() bool {
	return cc.emptyOnly && cc.caughtFilteredBody
}

// Write writes the response or ignores it.
func (cc *CodeCatcher) Write(buf []byte) (int, error) {
	// If WriteHeader was already called from the caller, this is a NOOP.
	// Otherwise, cc.code is actually a 200 here.
	cc.WriteHeader(cc.code)

	if cc.caughtFilteredCode && !cc.emptyOnly {
		// We don't care about the contents of the response,
		// since we want to serve the ones from the error page,
		// so we just drop them.
		return len(buf), nil
	}

	// write the value because was ignored in the WriteHeader below
	if !cc.caughtFilteredBody && !cc.headersSent {
		cc.log(fmt.Sprintf("Write called but no headers has been sent, code is %d", cc.code))
		// The copy is not appending the values,
		// to not repeat them in case any informational status code has been written.
		CopyHeaders(cc.responseWriter.Header(), cc.Header())
		cc.responseWriter.WriteHeader(cc.code)
		cc.headersSent = true
	}

	cc.caughtFilteredBody = true
	return cc.responseWriter.Write(buf)
}

// WriteHeader is, in the specific case of 1xx status codes, a direct call to the wrapped ResponseWriter, without marking headers as sent,
// allowing so further calls.
func (cc *CodeCatcher) WriteHeader(code int) {
	if cc.headersSent || (cc.caughtFilteredCode && !cc.emptyOnly) {
		return
	}

	// Handling informational headers.
	if code >= 100 && code <= 199 {
		cc.log(fmt.Sprintf("WriteHeader called with code %d which is informational", code))
		// Multiple informational status codes can be used,
		// so here the copy is not appending the values to not repeat them.
		CopyHeaders(cc.responseWriter.Header(), cc.Header())
		cc.responseWriter.WriteHeader(code)
		return
	}

	cc.code = code
	for _, block := range cc.httpCodeRanges {
		if cc.code >= block[0] && cc.code <= block[1] {
			cc.log(fmt.Sprintf("WriteHeader called with code %d which is on the expected range", code))
			cc.caughtFilteredCode = true
			// it will be up to the caller to send the headers,
			// so it is out of our hands now.
			return
		}
	}

	cc.log(fmt.Sprintf("WriteHeader called with code %d", code))
	// The copy is not appending the values,
	// to not repeat them in case any informational status code has been written.
	CopyHeaders(cc.responseWriter.Header(), cc.Header())
	cc.responseWriter.WriteHeader(cc.code)
	cc.headersSent = true
}

// Hijack hijacks the connection.
func (cc *CodeCatcher) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := cc.responseWriter.(http.Hijacker); ok {
		return hj.Hijack()
	}
	return nil, nil, fmt.Errorf("%T is not a http.Hijacker", cc.responseWriter)
}

// Flush sends any buffered data to the client.
func (cc *CodeCatcher) Flush() {
	// If WriteHeader was already called from the caller, this is a NOOP.
	// Otherwise, cc.code is actually a 200 here.
	cc.WriteHeader(cc.code)

	// We don't care about the contents of the response,
	// since we want to serve the ones from the error page,
	// so we just don't flush.
	// (e.g., To prevent superfluous WriteHeader on request with a
	// `Transfert-Encoding: chunked` header).
	if cc.caughtFilteredCode {
		return
	}

	if flusher, ok := cc.responseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
