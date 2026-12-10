package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"flag"
	"fmt"
	"github.com/coder/websocket"
	"github.com/elazarl/goproxy"
	"github.com/mccutchen/go-httpbin/v2/httpbin"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const wsEchoPath = "/ws/echo"

// wsEcho upgrades the request to a websocket and echoes every message back
// with the type (text/binary) it arrived with.
func wsEcho(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"*"}})
	if err != nil {
		log.Printf("websocket accept: %v", err)
		return
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(1 << 20)

	for {
		typ, msg, err := c.Read(r.Context())
		if err != nil {
			if websocket.CloseStatus(err) == -1 {
				log.Printf("websocket read: %v", err)
			}
			return
		}
		if err = c.Write(r.Context(), typ, msg); err != nil {
			log.Printf("websocket write: %v", err)
			return
		}
	}
}

// withWebsocket serves the websocket echo endpoint and passes everything
// else to next untouched.
func withWebsocket(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == wsEchoPath {
			wsEcho(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func runHTTP(port int, handler http.Handler) chan error {
	done := make(chan error)
	go func() {
		done <- http.ListenAndServe("127.0.0.1:"+strconv.Itoa(port), handler)
	}()
	return done
}

func runHTTPS(port int, handler http.Handler) chan error {
	done := make(chan error)
	server := http.Server{
		Handler: handler,
		Addr:    fmt.Sprintf("127.0.0.1:%d", port),
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{serverCert},
			ClientAuth:   tls.RequestClientCert,
		}}

	go func() {
		done <- server.ListenAndServeTLS("", "")
	}()
	return done
}

type authHandler struct {
}

func (a authHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	certs := request.TLS.PeerCertificates
	if len(certs) == 0 {
		writer.WriteHeader(http.StatusUnauthorized)
		_, _ = writer.Write([]byte("I don't know you"))
	} else {
		_, _ = writer.Write([]byte("you are '" + certs[0].Subject.String() + "' by " + certs[0].Issuer.String()))
	}
}

func runClientAuth(port int) chan error {
	done := make(chan error)
	server := http.Server{
		Handler: new(authHandler),
		Addr:    fmt.Sprintf("127.0.0.1:%d", port),
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{serverCert},
			ClientAuth:   tls.RequestClientCert,
		}}

	go func() {
		done <- server.ListenAndServeTLS("", "")
	}()
	return done
}

func runEchoServer(port int) chan error {
	done := make(chan error)
	cfg := &tls.Config{}
	cfg.Certificates = append(cfg.Certificates, serverCert)

	go func() {
		server, err := tls.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port), cfg)
		if err != nil {
			done <- err
			return
		}

		for {
			clt, err := server.Accept()
			if err != nil {
				done <- err
				return
			}

			go func() {
				defer func(clt net.Conn) {
					_ = clt.Close()
				}(clt)

				buf := make([]byte, 1024)
				for {
					n, err := clt.Read(buf)
					if err != nil {
						return
					}
					if wc, err := clt.Write(buf[:n]); err != nil || wc != n {
						return
					}
				}
			}()
		}
	}()
	return done
}

var serverCert tls.Certificate

func loadServerCert(ca string, caKey string) {
	caCert, err := tls.LoadX509KeyPair(ca, caKey)
	if err != nil {
		panic(err)
	}
	caX509, _ := x509.ParseCertificate(caCert.Certificate[0])

	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}

	templ := &x509.Certificate{
		Subject: pkix.Name{
			Country:      []string{"US"},
			Organization: []string{"OpenZiti"},
			CommonName:   "Test Server",
		},
		DNSNames:    []string{"localhost"},
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
		NotBefore:   time.Now(),
		NotAfter:    time.Now().Add(24 * time.Hour),
		// Apple's TLS policy requires server certificates to carry an explicit
		// serverAuth EKU, so the applesec backend rejects the cert without it.
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	templ.SerialNumber = big.NewInt(42)
	serverX509, err := x509.CreateCertificate(rand.Reader, templ, caX509, serverKey.Public(), caCert.PrivateKey)
	if err != nil {
		panic(err)
	}

	serverCert = tls.Certificate{
		PrivateKey: serverKey,
	}
	serverCert.Certificate = append(serverCert.Certificate, serverX509)
}

func runProxy(port int) chan error {
	done := make(chan error)
	proxy := goproxy.NewProxyHttpServer()
	proxy.Verbose = true
	proxy.KeepHeader = true
	proxy.KeepDestinationHeaders = true
	go func() {
		done <- http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", port), proxy)
	}()
	return done
}

func main() {
	ca := flag.String("ca", "", "CA certificate")
	caKey := flag.String("ca-key", "", "CA private key")
	background := flag.Bool("background", false, "run in the background and return once the server is ready")
	pidFile := flag.String("pid-file", "", "background server PID file")
	logFile := flag.String("log-file", "", "background server log file (default: PID file plus .log)")
	stop := flag.Bool("stop", false, "stop the background server identified by -pid-file")
	flag.Parse()

	if *stop {
		if err := stopServer(*pidFile); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *background {
		if err := startBackground(*pidFile, *logFile, *ca, *caKey); err != nil {
			log.Fatal(err)
		}
		return
	}

	loadServerCert(*ca, *caKey)

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	httpb := httpbin.New(
		func(httpBin *httpbin.HTTPBin) {
			httpBin.Observer = func(_ context.Context, result httpbin.Result) {
				log.Print(result)
			}
		})

	handler := withWebsocket(httpb)

	var err any
	select {
	case err = <-runHTTP(8080, handler):
	case err = <-runHTTPS(8443, handler):
	case err = <-runClientAuth(9443):
	case err = <-runEchoServer(7443):
	case err = <-runProxy(13128):
	case err = <-sigs:
	}

	if err != nil {
		fmt.Println(err)
	}
}

var serverPorts = []string{"8080", "8443", "9443", "7443", "13128"}

func startBackground(pidFile string, logFile string, ca string, caKey string) error {
	if pidFile == "" {
		return errors.New("-background requires -pid-file")
	}
	if logFile == "" {
		logFile = pidFile + ".log"
	}

	// Clean up a server left behind by an interrupted CTest run.
	if _, err := os.Stat(pidFile); err == nil {
		if err := stopServer(pidFile); err != nil {
			return fmt.Errorf("clean up previous server: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	executable, err := os.Executable()
	if err != nil {
		return err
	}
	logOutput, err := os.OpenFile(logFile, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer logOutput.Close()

	cmd := exec.Command(executable, "-ca", ca, "-ca-key", caKey)
	cmd.Stdout = logOutput
	cmd.Stderr = logOutput
	if err := cmd.Start(); err != nil {
		return err
	}
	process := cmd.Process
	pid := process.Pid
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		_ = process.Kill()
		_ = process.Release()
		return err
	}

	if err := waitForPorts(15 * time.Second); err != nil {
		_ = process.Kill()
		_ = process.Release()
		_ = os.Remove(pidFile)
		return fmt.Errorf("start test server: %w\n%s", err, readLogTail(logFile))
	}
	if err := process.Release(); err != nil {
		return err
	}
	fmt.Printf("test server running with PID %d\n", pid)
	return nil
}

func stopServer(pidFile string) error {
	if pidFile == "" {
		return errors.New("-stop requires -pid-file")
	}
	contents, err := os.ReadFile(pidFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(contents)))
	if err != nil {
		return fmt.Errorf("read %s: %w", pidFile, err)
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	_ = process.Kill()
	_ = process.Release()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if portsClosed() {
			if err := os.Remove(pidFile); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			fmt.Printf("test server %d stopped\n", pid)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("test server %d still has open ports", pid)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func waitForPorts(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if portsOpen() {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("timed out waiting for ports " + strings.Join(serverPorts, ", "))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func portsOpen() bool {
	for _, port := range serverPorts {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), 200*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
	}
	return true
}

func portsClosed() bool {
	for _, port := range serverPorts {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return false
		}
	}
	return true
}

func readLogTail(path string) string {
	contents, err := os.ReadFile(path)
	if err != nil || len(contents) == 0 {
		return ""
	}
	const maxTail = 4000
	if len(contents) > maxTail {
		contents = contents[len(contents)-maxTail:]
	}
	return string(contents)
}
