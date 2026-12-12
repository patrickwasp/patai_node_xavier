package api

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"patai/console/internal/rootd"
)

// A person's computers of a service run for each person, such as Chat's computer (docs/apps.md, The computer): the
// app's own server asks for one through the gateway for apps, with the app's key, saying whose it is in X-User-Id and
// which of theirs in X-Computer, its own name for it, such as patbot, and X-Computer-Kind: temporary for one that's
// deleted when it stops. Only the app holds that key, so the headers are the app's word. The gateway has patai-rootd
// start the computer when it's first used, sends each request on with its container's own key in place of the app's,
// and stops it once it has gone unused for personIdle. So the app's key never reaches a container a person can run
// commands in. One runs at a time on the unit, whose room is reserved while its API is on (patai-workload, reserved):
// another that's idle, anyone's, is stopped first, its files kept, and one that's busy means no room now, no_room.
//
// At /computers/ the app deletes a person's computers, one by its name or all of them, as when their patbot or they are
// deleted. The reaper also has the unit sweep those unused for 30 days, once an hour.

const (
	personIdle  = 10 * time.Minute
	personStart = 2 * time.Minute
	// The longest sign-in message a WebSocket's first frame may be.
	signInMax  = 64 << 10
	sweepEvery = time.Hour
)

// errNoRoom is the answer while another computer is busy: one runs at a time.
var errNoRoom = errors.New("no room for another computer now: another is in use")

// computerLabel is what an app may call a computer.
var computerLabel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]{0,99}$`)

type person struct {
	target    *url.URL // nil until it's known to run
	key       string
	used      time.Time
	open      int  // requests going on, a WebSocket among them
	temporary bool // its files go when it stops
}

type people struct {
	mu        sync.Mutex
	byName    map[string]*person // by <service>/<person>/<computer>
	reaper    sync.Once
	lastSweep time.Time
}

// hashed is part of a hash of what's given, as the unit names people and computers: it says nothing about them and
// can't be a path.
func hashed(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// personOf is who a request is for, as the unit names them, from what the app calls them.
func personOf(app string, r *http.Request) (string, bool) {
	id := r.Header.Get("X-User-Id")
	if id == "" || len(id) > 256 {
		return "", false
	}
	return hashed(app, id), true
}

// computer is one of a person's computers, as a request names it.
type computer struct {
	who, name, label string
	temporary        bool
}

// computerOf is the computer a request is for: the person's, by the app's name for it.
func computerOf(app string, r *http.Request) (computer, bool) {
	who, ok := personOf(app, r)
	label := r.Header.Get("X-Computer")
	if !ok || !computerLabel.MatchString(label) {
		return computer{}, false
	}
	return computer{who: who, name: hashed(app, r.Header.Get("X-User-Id"), label), label: label,
		temporary: r.Header.Get("X-Computer-Kind") == "temporary"}, true
}

// roomFor makes room for the computer name, as one runs at a time on the unit: another that's idle, anyone's, is
// stopped, its files kept. It says whether there's room, which there isn't while another is busy, a request to it going
// on or its terminal open.
func (s *Server) roomFor(service, name string) bool {
	s.persons.mu.Lock()
	var others []string
	for other, p := range s.persons.byName {
		if other == name || !strings.HasPrefix(other, service+"/") {
			continue
		}
		if p.open > 0 {
			s.persons.mu.Unlock()
			return false
		}
		others = append(others, other)
	}
	for _, other := range others {
		delete(s.persons.byName, other)
	}
	s.persons.mu.Unlock()
	for _, other := range others {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		if _, err := s.Rootd.Call(ctx, rootd.Request{Verb: "person-stop", Target: other}); err != nil {
			log.Printf("stopping %s: %v", other, err)
		}
		cancel()
	}
	return true
}

// learnRunning adds each computer that runs which the gateway hasn't seen, as after the console restarts, its time
// starting now, and says whether there was one.
func (s *Server) learnRunning(ctx context.Context) bool {
	v, err := s.view(ctx)
	if err != nil {
		return false
	}
	learned := false
	s.persons.mu.Lock()
	defer s.persons.mu.Unlock()
	if s.persons.byName == nil {
		s.persons.byName = map[string]*person{}
	}
	for service, list := range v.running {
		for _, who := range list {
			if name := service + "/" + who; s.persons.byName[name] == nil {
				s.persons.byName[name] = &person{used: time.Now()}
				learned = true
			}
		}
	}
	return learned
}

// openPerson has the computer started if it isn't known to run, and counts a request to it until done.
func (s *Server) openPerson(ctx context.Context, service string, c computer) (target *url.URL, key string, done func(), err error) {
	name := service + "/" + c.who + "/" + c.name
	s.persons.mu.Lock()
	p := s.persons.byName[name]
	if p != nil && p.target != nil {
		target, key = p.target, p.key
	}
	s.persons.mu.Unlock()
	if target == nil {
		ctx, cancel := context.WithTimeout(ctx, personStart)
		defer cancel()
		var resp rootd.Response
		for tried := false; ; tried = true {
			if !s.roomFor(service, name) {
				return nil, "", nil, errNoRoom
			}
			resp, err = s.Rootd.Call(ctx, rootd.Request{Verb: "person-start", Target: name, Temporary: c.temporary, Label: c.label})
			// Another runs that the gateway hadn't seen: once it knows, that one's stopped if it's idle.
			if err != nil && strings.Contains(err.Error(), "no room") && !tried && s.learnRunning(ctx) {
				continue
			}
			break
		}
		if err != nil && strings.Contains(err.Error(), "no room") {
			return nil, "", nil, errNoRoom
		}
		if err != nil {
			return nil, "", nil, err
		}
		var started struct{ Address, Key string }
		if err := json.Unmarshal([]byte(resp.Output), &started); err != nil {
			return nil, "", nil, errors.New("the node couldn't say where it is")
		}
		target, err = url.Parse(started.Address)
		if err != nil || target.Scheme != "http" || target.Hostname() != "127.0.0.1" || started.Key == "" {
			return nil, "", nil, errors.New("the node couldn't say where it is")
		}
		key = started.Key
	}
	s.persons.mu.Lock()
	if s.persons.byName == nil {
		s.persons.byName = map[string]*person{}
	}
	if p = s.persons.byName[name]; p == nil {
		p = &person{}
		s.persons.byName[name] = p
	}
	p.target, p.key, p.temporary = target, key, c.temporary
	p.open++
	p.used = time.Now()
	s.persons.mu.Unlock()
	return target, key, func() {
		s.persons.mu.Lock()
		p.open--
		p.used = time.Now()
		s.persons.mu.Unlock()
	}, nil
}

// forgetPerson is for a container that didn't answer: the next request has it started again.
func (s *Server) forgetPerson(name string) {
	s.persons.mu.Lock()
	if p := s.persons.byName[name]; p != nil {
		p.target = nil
	}
	s.persons.mu.Unlock()
}

// personHTTP sends a request with the app's key to the person's computer, under the route's prefix.
func (s *Server) personHTTP(w http.ResponseWriter, r *http.Request, app, service, prefix string) {
	path := strings.TrimPrefix(r.URL.Path, strings.TrimSuffix(prefix, "/"))
	c, known := computerOf(app, r)
	if !known {
		apiError(w, http.StatusBadRequest, "invalid_request_error", "no_person",
			"say whose it is in X-User-Id, and which of their computers in X-Computer")
		return
	}
	target, key, done, err := s.openPerson(r.Context(), service, c)
	if errors.Is(err, errNoRoom) {
		apiError(w, http.StatusServiceUnavailable, "server_error", "no_room", err.Error())
		return
	}
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "server_error", "unavailable", err.Error())
		return
	}
	defer done()
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path, pr.Out.URL.RawPath = path, ""
			pr.Out.Header.Set("Authorization", "Bearer "+key)
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			s.forgetPerson(service + "/" + c.who + "/" + c.name)
			apiError(w, http.StatusBadGateway, "server_error", "unavailable", "it isn't answering")
		},
	}
	proxy.ServeHTTP(w, r)
}

func isWebSocket(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket") &&
		strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade")
}

// personSocket is a WebSocket to a person's container. The app signs in with its first message, as Open Terminal takes
// it, {"type": "auth", "token": key}, not a header, so the gateway answers the handshake itself, with no extension, so that frames pass as they are, and reads that
// message. With the app's key, it opens one of its own to the person's container and sends the message on with the
// container's key in its place. Then it passes frames both ways.
func (s *Server) personSocket(w http.ResponseWriter, r *http.Request, v *view) {
	challenge := r.Header.Get("Sec-WebSocket-Key")
	if r.Method != http.MethodGet || challenge == "" || r.Header.Get("Sec-WebSocket-Version") != "13" {
		http.Error(w, "not a WebSocket", http.StatusBadRequest)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "not a WebSocket", http.StatusInternalServerError)
		return
	}
	client, buffered, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer client.Close()
	fmt.Fprintf(buffered, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Accept: %s\r\n\r\n", accept(challenge))
	if buffered.Flush() != nil {
		return
	}
	client.SetReadDeadline(time.Now().Add(30 * time.Second))
	message, err := readText(buffered.Reader)
	if err != nil {
		return
	}
	var signIn map[string]any
	if json.Unmarshal(message, &signIn) != nil {
		return
	}
	token, _ := signIn["token"].(string)
	sum := sha256.Sum256([]byte(token))
	app, ok := v.keys[hex.EncodeToString(sum[:])]
	if !ok || token == "" {
		return
	}
	service, prefix, ok := find(v.people[app], r.URL.Path)
	if !ok {
		return
	}
	c, ok := computerOf(app, r)
	if !ok {
		return
	}
	target, key, done, err := s.openPerson(context.Background(), service, c)
	if err != nil {
		return
	}
	defer done()
	upstream, err := net.DialTimeout("tcp", target.Host, 10*time.Second)
	if err != nil {
		s.forgetPerson(service + "/" + c.who + "/" + c.name)
		return
	}
	defer upstream.Close()
	ours := make([]byte, 16)
	rand.Read(ours)
	challenge = base64.StdEncoding.EncodeToString(ours)
	path := strings.TrimPrefix(r.URL.Path, strings.TrimSuffix(prefix, "/"))
	if r.URL.RawQuery != "" {
		path += "?" + r.URL.RawQuery
	}
	request := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n", path, target.Host, challenge)
	// Who it's for and in which chat, as the app said: its own headers, never a credential.
	for name, values := range r.Header {
		if strings.HasPrefix(name, "X-") && len(values) > 0 && !strings.ContainsAny(values[0], "\r\n") {
			request += name + ": " + values[0] + "\r\n"
		}
	}
	upstream.SetDeadline(time.Now().Add(30 * time.Second))
	if _, err := io.WriteString(upstream, request+"\r\n"); err != nil {
		return
	}
	reader := bufio.NewReader(upstream)
	answer, err := http.ReadResponse(reader, nil)
	if err != nil || answer.StatusCode != http.StatusSwitchingProtocols || answer.Header.Get("Sec-WebSocket-Accept") != accept(challenge) {
		return
	}
	signIn["token"] = key
	message, _ = json.Marshal(signIn)
	if writeText(upstream, message) != nil {
		return
	}
	client.SetReadDeadline(time.Time{})
	upstream.SetDeadline(time.Time{})
	finished := make(chan struct{}, 2)
	go func() {
		io.Copy(upstream, buffered.Reader)
		finished <- struct{}{}
	}()
	go func() {
		io.Copy(client, reader)
		finished <- struct{}{}
	}()
	<-finished
}

// accept is the answer to a WebSocket handshake's challenge (RFC 6455, 4.2.2).
func accept(challenge string) string {
	sum := sha1.Sum([]byte(challenge + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// readText reads a client's first frame, which has to be one masked text frame, and unmasks it.
func readText(r *bufio.Reader) ([]byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	size := uint64(head[1] & 0x7f)
	switch size {
	case 126:
		var n [2]byte
		if _, err := io.ReadFull(r, n[:]); err != nil {
			return nil, err
		}
		size = uint64(binary.BigEndian.Uint16(n[:]))
	case 127:
		var n [8]byte
		if _, err := io.ReadFull(r, n[:]); err != nil {
			return nil, err
		}
		size = binary.BigEndian.Uint64(n[:])
	}
	if head[0] != 0x81 || head[1]&0x80 == 0 || size > signInMax {
		return nil, errors.New("not a sign-in")
	}
	var mask [4]byte
	if _, err := io.ReadFull(r, mask[:]); err != nil {
		return nil, err
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	return payload, nil
}

// writeText writes one text frame as a client does, masked.
func writeText(w io.Writer, payload []byte) error {
	frame := []byte{0x81}
	switch n := len(payload); {
	case n < 126:
		frame = append(frame, 0x80|byte(n))
	case n < 1<<16:
		frame = append(frame, 0x80|126)
		frame = binary.BigEndian.AppendUint16(frame, uint16(n))
	default:
		frame = append(frame, 0x80|127)
		frame = binary.BigEndian.AppendUint64(frame, uint64(n))
	}
	mask := make([]byte, 4)
	rand.Read(mask)
	frame = append(frame, mask...)
	for i, b := range payload {
		frame = append(frame, b^mask[i%4])
	}
	_, err := w.Write(frame)
	return err
}

// computers is /computers/ for an app with a service run for each person: DELETE /computers/<name> deletes one of the
// person's, with its files, and DELETE /computers/ every one they have.
func (s *Server) computers(w http.ResponseWriter, r *http.Request, app string, v *view) {
	services := map[string]bool{}
	for _, service := range v.people[app] {
		services[service] = true
	}
	if len(services) != 1 {
		apiError(w, http.StatusNotFound, "invalid_request_error", "unknown_url", "this app has no computers")
		return
	}
	var service string
	for one := range services {
		service = one
	}
	who, ok := personOf(app, r)
	if !ok {
		apiError(w, http.StatusBadRequest, "invalid_request_error", "no_person", "say whose they are in X-User-Id")
		return
	}
	label := strings.TrimPrefix(r.URL.Path, "/computers/")
	if label != "" && !computerLabel.MatchString(label) {
		apiError(w, http.StatusBadRequest, "invalid_request_error", "bad_computer", "that isn't a computer's name")
		return
	}
	if r.Method != http.MethodDelete {
		apiError(w, http.StatusMethodNotAllowed, "invalid_request_error", "method_not_allowed", "DELETE")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	target := service + "/" + who
	if label != "" {
		target += "/" + hashed(app, r.Header.Get("X-User-Id"), label)
	}
	s.persons.mu.Lock()
	for name := range s.persons.byName {
		if name == target || strings.HasPrefix(name, target+"/") {
			delete(s.persons.byName, name)
		}
	}
	s.persons.mu.Unlock()
	if _, err := s.Rootd.Call(ctx, rootd.Request{Verb: "person-delete", Target: target}); err != nil {
		apiError(w, http.StatusServiceUnavailable, "server_error", "unavailable", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// reapPeople stops each computer once it has gone unused for personIdle, and has the unit sweep those unused for 30
// days once an hour. One running that the gateway hasn't seen, as after the console restarts, starts its time when
// it's found.
func (s *Server) reapPeople() {
	for range time.Tick(time.Minute) {
		if time.Since(s.persons.lastSweep) > sweepEvery {
			s.persons.lastSweep = time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			if _, err := s.Rootd.Call(ctx, rootd.Request{Verb: "person-sweep"}); err != nil {
				log.Printf("sweeping computers: %v", err)
			}
			cancel()
		}
		s.learnRunning(context.Background())
		var idle []string
		s.persons.mu.Lock()
		for name, p := range s.persons.byName {
			if p.open == 0 && time.Since(p.used) > personIdle {
				idle = append(idle, name)
				delete(s.persons.byName, name)
			}
		}
		s.persons.mu.Unlock()
		for _, name := range idle {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			if _, err := s.Rootd.Call(ctx, rootd.Request{Verb: "person-stop", Target: name}); err != nil {
				log.Printf("stopping %s: %v", name, err)
			}
			cancel()
		}
	}
}
