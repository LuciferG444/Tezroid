package main

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Android has no file that names its DNS servers, and a VPN or private DNS
// must be respected. So names are looked up by Android itself: the resolver
// talks to a small DNS server in this process, which asks the app.

var (
	askMu sync.Mutex
	askN  int
	asked = map[string]chan []netip.Addr{}
)

func askAndroid() {
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		a, b := net.Pipe()
		go serveDNS(b)
		return a, nil
	}}
}

// answer takes a line such as "7 93.184.216.34,2606:2800::1".
func answer(line string) {
	id, list, _ := strings.Cut(line, " ")
	askMu.Lock()
	c := asked[id]
	delete(asked, id)
	askMu.Unlock()
	if c == nil {
		return
	}
	var l []netip.Addr
	for _, x := range strings.Split(list, ",") {
		if a, err := netip.ParseAddr(strings.TrimSpace(x)); err == nil {
			l = append(l, a.Unmap().WithZone(""))
		}
	}
	c <- l
}

func lookup(host string) []netip.Addr {
	c := make(chan []netip.Addr, 1)
	askMu.Lock()
	askN++
	id := strconv.Itoa(askN)
	asked[id] = c
	askMu.Unlock()
	say("DNS %s %s", id, host)
	select {
	case l := <-c:
		return l
	case <-time.After(15 * time.Second):
		askMu.Lock()
		delete(asked, id)
		askMu.Unlock()
		return nil
	}
}

// serveDNS answers one connection, in the form that DNS has over TCP.
func serveDNS(c net.Conn) {
	defer c.Close()
	for {
		var n [2]byte
		if _, err := io.ReadFull(c, n[:]); err != nil {
			return
		}
		q := make([]byte, binary.BigEndian.Uint16(n[:]))
		if _, err := io.ReadFull(c, q); err != nil {
			return
		}
		a, err := reply(q)
		if err != nil {
			return
		}
		if _, err := c.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(a))), a...)); err != nil {
			return
		}
	}
}

func reply(msg []byte) ([]byte, error) {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil {
		return nil, err
	}
	q, err := p.Question()
	if err != nil {
		return nil, err
	}
	var l []netip.Addr
	host := strings.TrimSuffix(q.Name.String(), ".")
	want := q.Type == dnsmessage.TypeA || q.Type == dnsmessage.TypeAAAA
	if want && !strings.ContainsAny(host, " \r\n") {
		l = lookup(host)
	}
	h.Response, h.RecursionAvailable, h.Authoritative = true, true, false
	if want && len(l) == 0 {
		h.RCode = dnsmessage.RCodeNameError
	}
	b := dnsmessage.NewBuilder(nil, h)
	b.EnableCompression()
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(q); err != nil {
		return nil, err
	}
	if err := b.StartAnswers(); err != nil {
		return nil, err
	}
	rh := dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 60}
	for _, a := range l {
		if a.Is4() && q.Type == dnsmessage.TypeA {
			err = b.AResource(rh, dnsmessage.AResource{A: a.As4()})
		} else if a.Is6() && q.Type == dnsmessage.TypeAAAA {
			err = b.AAAAResource(rh, dnsmessage.AAAAResource{AAAA: a.As16()})
		}
		if err != nil {
			return nil, err
		}
	}
	return b.Finish()
}
