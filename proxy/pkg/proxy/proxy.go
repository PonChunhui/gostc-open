package proxy

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/quic-go/quic-go/http3"
)

type Proxy struct {
	httpServer      *http.Server
	httpsServer     *http.Server
	http3Server     *http3.Server
	handler         http.Handler
	tlsConfig       *tls.Config
	router          atomic.Value
	routerMutex     *sync.Mutex
	certs           atomic.Value
	certsMutex      *sync.Mutex
	defaultCerts    *tls.Certificate
	autoCertManager *autocert.Manager
}

type ProxyConfig struct {
	Listen           string
	HttpPort         int
	HttpsPort        int
	AutoCertCacheDir string
	HTTP3            bool // 启用 HTTPS over QUIC（需 UDP 端口放行，默认关）
}

type HostRoute struct {
	Target   *url.URL
	Host     string
	AutoTLS  bool // 自动HTTPS
	AutoCert bool // 自动申请证书
	Proxy    *httputil.ReverseProxy
	WsProxy  *httputil.ReverseProxy
}

type HostRouter struct {
	level1Routes map[string]*HostRoute // 完全匹配（含 IP 路由）
	level2Routes map[string]*HostRoute // 模糊匹配（通配符）
	defaultRoute *HostRoute            // 兜底路由（无匹配时）
}

func (r *HostRouter) Match(req *http.Request) (*HostRoute, bool) {
	host := req.Host
	if strings.Contains(host, ":") {
		h, _, err := net.SplitHostPort(host)
		if err == nil {
			host = h
		}
	}
	if p, ok := r.level1Routes[host]; ok {
		return p, true
	}

	// 逐级剥离子域进行通配符匹配（使用已剥端口的 host），支持任意深度子域与非标端口
	for {
		index := strings.IndexByte(host, '.')
		if index < 0 {
			break
		}
		host = host[index+1:]
		if p, ok := r.level2Routes[host]; ok {
			return p, true
		}
	}
	if r.defaultRoute != nil {
		return r.defaultRoute, true
	}
	return nil, false
}

func NewProxy(cfg ProxyConfig) (*Proxy, error) {
	if cfg.HttpPort <= 0 && cfg.HttpsPort <= 0 {
		return nil, errors.New("http port or https port must be specified")
	}

	var proxy = &Proxy{
		routerMutex: &sync.Mutex{},
		certsMutex:  &sync.Mutex{},
	}
	proxy.router.Store(&HostRouter{
		level1Routes: make(map[string]*HostRoute),
		level2Routes: make(map[string]*HostRoute),
	})
	proxy.certs.Store(make(map[string]*tls.Certificate))

	proxy.autoCertManager = &autocert.Manager{
		Prompt: autocert.AcceptTOS,
		HostPolicy: func(ctx context.Context, host string) error {
			router, ok := proxy.router.Load().(*HostRouter)
			if !ok || router == nil {
				return errors.New("not allowed host")
			}
			if route, ok := router.level1Routes[host]; ok && route.AutoCert {
				return nil
			}
			return errors.New("not allowed host")
		},
		Cache: autocert.DirCache(cfg.AutoCertCacheDir),
	}

	cert, err := GenerateCert("easyfrp.sian.one")
	if err != nil {
		return nil, err
	}
	proxy.defaultCerts = &cert

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router, ok := proxy.router.Load().(*HostRouter)
		if !ok || router == nil {
			http.NotFound(w, r)
			return
		}

		p, ok := router.Match(r)
		if !ok {
			http.NotFound(w, r)
			return
		}

		// 自动 TLS 跳转
		if p.AutoTLS && r.TLS == nil {
			// 构造 HTTPS URL
			host := r.Host
			if strings.Contains(host, ":") {
				host, _, _ = net.SplitHostPort(host)
			}
			httpsURL := "https://" + host + ":" + strconv.Itoa(cfg.HttpsPort) + r.URL.RequestURI()
			http.Redirect(w, r, httpsURL, http.StatusMovedPermanently)
			return
		}

		if isWebSocket(r) {
			p.WsProxy.ServeHTTP(w, r)
		} else {
			p.Proxy.ServeHTTP(w, r)
		}
	})

	proxy.handler = handler

	if cfg.HttpPort > 0 {
		proxy.httpServer = &http.Server{
			Addr:    fmt.Sprintf("%s:%d", cfg.Listen, cfg.HttpPort),
			Handler: proxy.autoCertManager.HTTPHandler(handler),
		}
	}

	if cfg.HttpsPort > 0 {
		proxy.tlsConfig = &tls.Config{
			MinVersion: tls.VersionTLS10,
			GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
				certMap := proxy.certs.Load().(map[string]*tls.Certificate)
				if c := pickCertificate(certMap, hello.ServerName); c != nil {
					return c, nil
				}

				// 仅80端口，自动申请证书
				if cfg.HttpPort == 80 {
					if c, err := proxy.autoCertManager.GetCertificate(hello); err == nil && c != nil {
						return c, nil
					}
				}
				return proxy.defaultCerts, nil
			},
		}
		proxy.httpsServer = &http.Server{
			Addr:      fmt.Sprintf("%s:%d", cfg.Listen, cfg.HttpsPort),
			Handler:   handler,
			TLSConfig: proxy.tlsConfig,
		}
		if cfg.HTTP3 {
			proxy.http3Server = &http3.Server{
				Addr:      fmt.Sprintf("%s:%d", cfg.Listen, cfg.HttpsPort),
				Handler:   handler,
				TLSConfig: http3.ConfigureTLSConfig(proxy.tlsConfig),
			}
		}
	}
	return proxy, nil
}

func (p *Proxy) Start() error {
	// HTTP
	go func() {
		if p.httpServer != nil {
			log.Println("HTTP proxy listening on", p.httpServer.Addr)
			if err := p.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Println("HTTP server stopped:", err)
			}
		}
	}()
	// HTTPS
	go func() {
		if p.httpsServer != nil {
			log.Println("HTTPS proxy listening on", p.httpsServer.Addr)
			if err := p.httpsServer.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Println("HTTPS server stopped:", err)
			}
		}
	}()
	// HTTP/3 (QUIC)
	go func() {
		if p.http3Server != nil {
			log.Println("HTTP/3 proxy listening on", p.http3Server.Addr, "(udp)")
			if err := p.http3Server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Println("HTTP/3 server stopped:", err)
			}
		}
	}()
	return nil
}

func (p *Proxy) Stop() {
	ctx := context.Background()
	if p.httpServer != nil {
		_ = p.httpServer.Shutdown(ctx)
	}
	if p.httpsServer != nil {
		_ = p.httpsServer.Shutdown(ctx)
	}
	if p.http3Server != nil {
		_ = p.http3Server.Close()
	}
}

// SetDefaultRoute 设置兜底路由：当请求 Host 无任何匹配时使用（对应配置 default 段）。
func (p *Proxy) SetDefaultRoute(cfg LoadRouteConfig) {
	p.routerMutex.Lock()
	defer p.routerMutex.Unlock()
	router := p.router.Load().(*HostRouter)
	if cfg.Target == "" {
		router.defaultRoute = nil
		p.router.Store(router)
		return
	}
	target, err := url.Parse(cfg.Target)
	if err != nil {
		log.Println("default route", err)
		return
	}
	reversProxy, wsReversProxy, err := newReverseProxy(target, cfg.Rewrite, cfg.Sni, cfg.Origin)
	if err != nil {
		log.Println("default route", err)
		return
	}
	router.defaultRoute = &HostRoute{
		Target:  target,
		Host:    cfg.Host,
		AutoTLS: cfg.AutoTLS,
		Proxy:   reversProxy,
		WsProxy: wsReversProxy,
	}
	p.router.Store(router)
}

type LoadRouteConfig struct {
	Host     string
	Target   string
	Rewrite  bool
	Sni      string
	Origin   string
	AutoTLS  bool
	AutoCert bool
}

func (p *Proxy) LoadRoutes(routeConfigs []LoadRouteConfig) {
	router := HostRouter{
		level1Routes: make(map[string]*HostRoute),
		level2Routes: make(map[string]*HostRoute),
	}
	for _, r := range routeConfigs {
		target, err := url.Parse(r.Target)
		if err != nil {
			log.Println(r.Host, err)
			continue
		}
		reversProxy, wsReversProxy, err := newReverseProxy(target, r.Rewrite, r.Sni, r.Origin)
		if err != nil {
			log.Println(r.Host, err)
			continue
		}

		hostRoute := &HostRoute{
			Target:   target,
			Host:     r.Host,
			AutoTLS:  r.AutoTLS,
			AutoCert: r.AutoCert,
			Proxy:    reversProxy,
			WsProxy:  wsReversProxy,
		}
		if strings.HasPrefix(r.Host, "*.") || strings.HasPrefix(r.Host, ".") {
			index := strings.IndexByte(r.Host, '.')
			router.level2Routes[r.Host[index+1:]] = hostRoute
		} else {
			router.level1Routes[r.Host] = hostRoute
		}
	}
	p.router.Store(&router)
}

func (p *Proxy) AddRoute(cfg LoadRouteConfig) {
	p.routerMutex.Lock()
	defer p.routerMutex.Unlock()
	router := p.router.Load().(*HostRouter)
	target, err := url.Parse(cfg.Target)
	if err != nil {
		log.Println(cfg.Host, err)
		return
	}
	reversProxy, wsReversProxy, err := newReverseProxy(target, cfg.Rewrite, cfg.Sni, cfg.Origin)
	if err != nil {
		log.Println(cfg.Host, err)
		return
	}

	hostRoute := &HostRoute{
		Target:   target,
		Host:     cfg.Host,
		AutoTLS:  cfg.AutoTLS,
		AutoCert: cfg.AutoCert,
		Proxy:    reversProxy,
		WsProxy:  wsReversProxy,
	}
	if strings.HasPrefix(cfg.Host, "*.") || strings.HasPrefix(cfg.Host, ".") {
		index := strings.IndexByte(cfg.Host, '.')
		router.level2Routes[cfg.Host[index+1:]] = hostRoute
	} else {
		router.level1Routes[cfg.Host] = hostRoute
	}
	p.router.Store(router)
}

func (p *Proxy) DelRoute(host string) {
	p.routerMutex.Lock()
	defer p.routerMutex.Unlock()
	router := p.router.Load().(*HostRouter)
	delete(router.level1Routes, host)
	delete(router.level2Routes, host)
	p.router.Store(router)
}

type LoadCertConfig struct {
	Host     string
	CertFile string
	KeyFile  string
}

// pickCertificate 按 SNI 选证书：精确匹配优先，其次逐级向上匹配通配符（*.parent），
// 最后才回退到父域精确证书，避免通配符证书被同域裸证书覆盖。
func pickCertificate(certMap map[string]*tls.Certificate, serverName string) *tls.Certificate {
	if serverName == "" {
		return nil
	}
	if c, ok := certMap[serverName]; ok {
		return c
	}
	sni := serverName
	for {
		index := strings.IndexByte(sni, '.')
		if index < 0 {
			break
		}
		sni = sni[index+1:]
		if c, ok := certMap["*."+sni]; ok {
			return c
		}
	}
	return nil
}

func (p *Proxy) LoadCerts(certConfigs []LoadCertConfig) {
	certs := make(map[string]*tls.Certificate)
	for _, c := range certConfigs {
		x509Cert, err := tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
		if err != nil {
			log.Println(c.Host, err)
			continue
		}
		certs[c.Host] = &x509Cert
	}
	p.certs.Store(certs)
}

func (p *Proxy) AddCert(cfg LoadCertConfig) {
	p.certsMutex.Lock()
	defer p.certsMutex.Unlock()
	certs := p.certs.Load().(map[string]*tls.Certificate)
	x509Cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		log.Println(cfg.Host, err)
		return
	}
	certs[cfg.Host] = &x509Cert
	p.certs.Store(certs)
}

func (p *Proxy) DelCert(host string) {
	p.certsMutex.Lock()
	defer p.certsMutex.Unlock()
	certs := p.certs.Load().(map[string]*tls.Certificate)
	delete(certs, host)
	p.certs.Store(certs)
}

type LoadCertFromBytesConfig struct {
	Host string
	Cert *tls.Certificate
}

func (p *Proxy) LoadCertsFromBytes(certConfigs []LoadCertFromBytesConfig) {
	certs := make(map[string]*tls.Certificate)
	for _, c := range certConfigs {
		if c.Cert == nil {
			continue
		}
		certs[c.Host] = c.Cert
	}
	p.certs.Store(certs)
}

func (p *Proxy) AddCertFromBytes(cfg LoadCertFromBytesConfig) {
	p.certsMutex.Lock()
	defer p.certsMutex.Unlock()
	certs := p.certs.Load().(map[string]*tls.Certificate)
	if cfg.Cert == nil {
		return
	}
	certs[cfg.Host] = cfg.Cert
	p.certs.Store(certs)
}

func LoadCertFromBytes(cert, key string) (tls.Certificate, error) {
	return tls.X509KeyPair([]byte(cert), []byte(key))
}

func newReverseProxy(u *url.URL, rewrite bool, sni, origin string) (*httputil.ReverseProxy, *httputil.ReverseProxy, error) {
	serverName := u.Hostname()
	if sni != "" {
		serverName = sni
	}

	rewriteFunc := func(r *httputil.ProxyRequest) {
		r.SetURL(u)
		r.SetXForwarded()

		// 处理Host请求头
		if rewrite {
			r.Out.Host = r.In.Host
		} else {
			r.Out.Host = u.Host
		}

		o := r.In.Header.Get("Origin")
		if o != "" {
			if origin != "" {
				r.Out.Header.Set("Origin", origin)
			} else {
				r.Out.Header.Set("Origin", o)
			}
		}

		// 隧道审查：请求采样（capped tee，关闭态零开销）
		sampleRequest(r)
	}
	transport := http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // 支持自签名 HTTPS
			ServerName:         serverName,
		},
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 5 * time.Second,
	}
	wsTransport := http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // 支持自签名 HTTPS
			ServerName:         serverName,
		},
		DisableKeepAlives:     true,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 5 * time.Second,
	}

	modifyResponseFunc := func(resp *http.Response) error {
		// 如果是 WebSocket Upgrade，什么都不做
		if resp.StatusCode == http.StatusSwitchingProtocols {
			return nil
		}

		// 隧道审查：响应采样（101 已跳过；capped tee，关闭态零开销）。
		// 须在 Location 改写分支之前，保证无 Location 的响应也被采样。
		sampleResponse(resp)

		loc := resp.Header.Get("Location")
		if loc == "" {
			return nil
		}

		// 获取客户端原始 Host 和协议
		xForwardedHost := resp.Request.Header.Get("X-Forwarded-Host")
		xForwardProto := resp.Request.Header.Get("X-Forwarded-Proto")

		locURL, err := url.Parse(loc)
		if err != nil {
			return nil
		}

		if locURL.Host == xForwardedHost || locURL.Host == u.Host {
			locURL.Scheme = xForwardProto
			locURL.Host = xForwardedHost
		}

		resp.Header.Set("Location", locURL.String())
		return nil
	}

	return &httputil.ReverseProxy{
			FlushInterval:  -1,
			Rewrite:        rewriteFunc,
			Transport:      &transport,
			ModifyResponse: modifyResponseFunc,
		}, &httputil.ReverseProxy{
			FlushInterval:  -1,
			Rewrite:        rewriteFunc,
			Transport:      &wsTransport,
			ModifyResponse: modifyResponseFunc,
		}, nil
}

func GenerateCert(host string) (tls.Certificate, error) {
	// 生成 ECDSA P256 私钥
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}

	// 证书模板
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName: host,
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour), // 1 年有效期
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{host},
	}

	// 自签证书
	certDER, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}

	// 将证书和私钥封装为 tls.Certificate
	tlsCert := tls.Certificate{
		Certificate: [][]byte{certDER},
		PrivateKey:  priv,
	}

	return tlsCert, nil
}

func isWebSocket(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Connection"), "Upgrade") &&
		strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}
