package redirect

import (
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"time"

	"github.com/dolfly/core/bypass"
	mdata "github.com/dolfly/core/metadata"
	mdutil "github.com/dolfly/x/metadata/util"
	"github.com/dolfly/x/registry"
)

type metadata struct {
	recorderPeriod time.Duration // reports a live session on this interval; 0 = one record per session, written when it ends.
	// readTimeout is passed to SnifferBuilder as the timeout for reading
	// upstream response headers during HTTP/TLS sniffing. It is NOT used
	// as a deadline on the initial client connection (unlike socks/ss
	// handlers), because redirect/tcp has no protocol handshake.
	// 0 or negative defaults to 15s.
	readTimeout time.Duration
	// idleTimeout is the idle read timeout applied to each direction of
	// the bidirectional pipe (xnet.Pipe) during raw forwarding and the
	// sniffing pass-through relay. A value of 0 or negative disables the
	// timeout entirely, relying on TCP keepalives and context cancellation
	// to detect dead connections.
	// Default: 0 (disabled).
	idleTimeout time.Duration
	tproxy      bool

	sniffing                    bool
	sniffingTimeout             time.Duration
	sniffingFallback            bool
	sniffingDialOriginalDst     bool
	sniffingWebsocket           bool
	sniffingWebsocketSampleRate float64

	certificate *x509.Certificate
	privateKey  crypto.PrivateKey
	alpn        string
	mitmBypass  bypass.Bypass
}

func (h *redirectHandler) parseMetadata(md mdata.Metadata) (err error) {
	h.md.recorderPeriod = mdutil.GetDuration(md, "recorder.period", "recorder.reportPeriod")

	h.md.readTimeout = mdutil.GetDuration(md, "readTimeout")
	if h.md.readTimeout <= 0 {
		h.md.readTimeout = 15 * time.Second
	}

	h.md.idleTimeout = mdutil.GetDuration(md, "idleTimeout")
	if h.md.idleTimeout < 0 {
		h.md.idleTimeout = 0
	}

	h.md.tproxy = mdutil.GetBool(md, "tproxy")

	h.md.sniffing = mdutil.GetBool(md, "sniffing")
	h.md.sniffingTimeout = mdutil.GetDuration(md, "sniffing.timeout")
	h.md.sniffingFallback = mdutil.GetBool(md, "sniffing.fallback")
	h.md.sniffingDialOriginalDst = mdutil.GetBool(md, "sniffing.dialOriginalDst")
	h.md.sniffingWebsocket = mdutil.GetBool(md, "sniffing.websocket")
	h.md.sniffingWebsocketSampleRate = mdutil.GetFloat(md, "sniffing.websocket.sampleRate")

	certFile := mdutil.GetString(md, "mitm.certFile", "mitm.caCertFile")
	keyFile := mdutil.GetString(md, "mitm.keyFile", "mitm.caKeyFile")
	if certFile != "" && keyFile != "" {
		tlsCert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return err
		}
		h.md.certificate, err = x509.ParseCertificate(tlsCert.Certificate[0])
		if err != nil {
			return err
		}
		h.md.privateKey = tlsCert.PrivateKey
	}
	h.md.alpn = mdutil.GetString(md, "mitm.alpn")
	h.md.mitmBypass = registry.BypassRegistry().Get(mdutil.GetString(md, "mitm.bypass"))

	return
}
