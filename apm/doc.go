// Package apm wires Elastic APM trace correlation fields into httpclient.
//
// It lives in its own Go module so programs that do not use Elastic APM never
// import go.elastic.co/apm or trigger its init() background tracer.
//
// Enable it once at startup:
//
//	apm.Enable()
package apm
