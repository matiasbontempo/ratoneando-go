package controllers

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"ratoneando/config"
	"ratoneando/products"
	"ratoneando/utils/cache"
	"ratoneando/utils/httpclient"
	"ratoneando/utils/logger"
)

// memory is a Redis that only knows GET and SET, which is all the cache uses.
type memory struct {
	mu   sync.Mutex
	kept map[string]string
}

func (m *memory) client() *redis.Client {
	return redis.NewClient(&redis.Options{DisableIndentity: true, Dialer: func(context.Context, string, string) (net.Conn, error) {
		ours, theirs := net.Pipe()
		go m.serve(ours)
		return theirs, nil
	}})
}

func (m *memory) serve(conn net.Conn) {
	defer conn.Close()
	in := bufio.NewReader(conn)
	number := func() int {
		line, _ := in.ReadString('\n')
		if len(line) < 2 {
			return 0
		}
		n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
		return n
	}
	for {
		args := make([]string, number())
		if len(args) == 0 {
			return
		}
		for i := range args {
			text := make([]byte, number()+2)
			if _, err := io.ReadFull(in, text); err != nil {
				return
			}
			args[i] = string(text[:len(text)-2])
		}

		answer := "-ERR unknown command\r\n"
		m.mu.Lock()
		switch strings.ToUpper(args[0]) {
		case "SET":
			m.kept[args[1]] = args[2]
			answer = "+OK\r\n"
		case "GET":
			answer = "$-1\r\n"
			if value, ok := m.kept[args[1]]; ok {
				answer = fmt.Sprintf("$%d\r\n%s\r\n", len(value), value)
			}
		}
		m.mu.Unlock()
		if _, err := io.WriteString(conn, answer); err != nil {
			return
		}
	}
}

// The same search in both countries, with and without the optional stores and in two postal codes, one after the other
// and with the cache on. Each one is asked to its stores only once, and always gets its own answer back.
func TestTheCacheNeverMixesCountriesStoresNorPlaces(t *testing.T) {
	previousLogger, previousTransport, previousCache, env := logger.Logger, httpclient.Client.Transport, cache.Client, config.ENV
	t.Cleanup(func() {
		logger.Logger, httpclient.Client.Transport, cache.Client, config.ENV = previousLogger, previousTransport, previousCache, env
		config.EXTRA_STORES = ""
	})
	logger.Logger = zerolog.New(io.Discard)
	config.ENV = "debug"
	kept := &memory{kept: map[string]string{}}
	cache.Client = kept.client()

	// Every answer has a price of its own, so one that comes from somewhere else is noticed.
	var mu sync.Mutex
	asked := 0
	httpclient.Client.Transport = transport(func(r *http.Request) string {
		if strings.Contains(r.URL.Path, "/checkout/") {
			return `[{"sellers":[{"id":"branch` + r.URL.Query().Get("postalCode") + `","name":"Sucursal"}]}]`
		}
		mu.Lock()
		asked++
		price := 1000 + asked
		mu.Unlock()
		return fmt.Sprintf(`{"data":{"productSearch":{"products":[{"productId":"7","productName":"Arroz 1 kg","linkText":"a",
			"items":[{"images":[{"imageUrl":"i"}],"sellers":[{"sellerDefault":true,"commertialOffer":{"Price":%d,"AvailableQuantity":1}}]}]}]}}}`, price)
	})

	type search struct{ extra, target, sources string }
	const (
		argentine = "carrefour diaonline disco jumbo masonline vea"
		colombian = "co-carulla co-jumbo co-megatiendas"
	)
	searches := []search{
		{"", "/?q=arroz", argentine},
		{"", "/?q=arroz&country=co", colombian},
		{"co-olimpica", "/?q=arroz&country=co", colombian + " co-olimpica"},
		{"co-mercacentro", "/?q=arroz&country=co", colombian + " co-mercacentro"},
		{"co-mercacentro,co-olimpica", "/?q=arroz&country=co", colombian + " co-mercacentro co-olimpica"},
		{"", "/?q=arroz&cp=5008", argentine},
		{"", "/?q=arroz&cp=5501", "carrefour diaonline jumbo masonline vea"}, // no Disco there,
		// Searches that look like the start of a key
		{"", "/?q=co:arroz", ""},
		{"", "/?q=co:arroz&country=co", ""},
		{"", "/?q=v2:arroz&country=co", ""},
	}

	first := map[search]string{}
	for round := 1; round <= 3; round++ {
		before := asked
		for _, search := range searches {
			config.EXTRA_STORES = search.extra
			answer := ask(t, search.target, "")
			var body struct{ Products []products.Schema }
			if err := json.Unmarshal(answer.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			found := map[string]bool{}
			var prices []string
			for _, product := range body.Products {
				found[product.Source] = true
				prices = append(prices, fmt.Sprint(product.Source, product.Price))
			}
			if got := strings.Join(slices.Sorted(maps.Keys(found)), " "); got != search.sources && search.sources != "" {
				t.Errorf("round %d, %s with %q answered with %s", round, search.target, search.extra, got)
			}
			slices.Sort(prices)
			if round == 1 {
				first[search] = strings.Join(prices, " ")
			} else if got := strings.Join(prices, " "); got != first[search] {
				t.Errorf("round %d, %s with %q: got %s, and it was %s", round, search.target, search.extra, got, first[search])
			}
		}
		if round > 1 && asked != before {
			t.Errorf("round %d asked the stores %d times", round, asked-before)
		}
		slices.Reverse(searches)
	}

	// The order in which the stores are named doesn't make another answer.
	before := asked
	config.EXTRA_STORES = "co-olimpica, co-mercacentro"
	ask(t, "/?q=arroz&country=co", "")
	if asked != before {
		t.Error("the same stores in another order were asked again")
	}
}
