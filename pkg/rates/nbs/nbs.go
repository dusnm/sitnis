// Package nbs reads the National Bank of Serbia's official middle
// exchange rate list (zvanični srednji kurs dinara) from its exchange rate
// web application: the list page for a date links the list's XML export.
// The NBS allows its files to be reused unchanged with the source shown.
package nbs

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"sitnis/pkg/models"
	"sitnis/pkg/pricelists/fetch"
)

const (
	// Origin is the NBS exchange rate application.
	Origin = "https://webappcenter.nbs.rs"
	// middleType is ExchangeRateListTypeID of the middle rate list.
	middleType = "3"
	// MaxPage and MaxXML cap what is read.
	MaxPage = 512 << 10
	MaxXML  = 256 << 10
)

var (
	// ErrNoList means the page for the date links no list (e.g. a day
	// without one).
	ErrNoList = errors.New("nbs: no exchange rate list")
	// ErrInvalid means a list didn't look like the middle rate list.
	ErrInvalid = errors.New("nbs: invalid exchange rate list")
)

// Downloader fetches a URL; *fetch.Fetcher implements it.
type Downloader interface {
	Download(ctx context.Context, rawURL string, prev fetch.Validators) (io.ReadCloser, fetch.Validators, bool, error)
}

// Client reads lists from the NBS.
type Client struct {
	dl Downloader
}

// New creates a client.
func New(dl Downloader) *Client {
	return &Client{dl: dl}
}

// PageURL is the middle rate list page for a date (in Belgrade).
func PageURL(date time.Time) string {
	q := url.Values{
		"isSearchExecuted":       {"true"},
		"Date":                   {date.Format("02.01.2006.")},
		"ExchangeRateListTypeID": {middleType},
	}

	return Origin + "/ExchangeRateWebApp/ExchangeRate/IndexByDate?" + q.Encode()
}

// Fetch reads the list for a date: the one the NBS shows for it.
func (c *Client) Fetch(ctx context.Context, date time.Time) (models.RateList, error) {
	page, err := c.get(ctx, PageURL(date), MaxPage)
	if err != nil {
		return models.RateList{}, fmt.Errorf("nbs: list page: %w", err)
	}

	link, err := XMLLink(page)
	if err != nil {
		return models.RateList{}, err
	}

	data, err := c.get(ctx, link, MaxXML)
	if err != nil {
		return models.RateList{}, fmt.Errorf("nbs: list XML: %w", err)
	}

	return Parse(data)
}

func (c *Client) get(ctx context.Context, u string, limit int64) ([]byte, error) {
	body, _, _, err := c.dl.Download(ctx, u, fetch.Validators{})
	if err != nil {
		return nil, err
	}
	defer body.Close()

	b, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}

	if int64(len(b)) > limit {
		return nil, fmt.Errorf("over %d bytes", limit)
	}

	return b, nil
}

// xmlLinkRE matches the page's XML export link of a middle rate list.
var xmlLinkRE = regexp.MustCompile(`href="(/ExchangeRateWebApp/ExchangeRate/Download\?ExchangeRateListID=([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})(?:&|&amp;)ExchangeRateListTypeName=srednjiKurs(?:&|&amp;)Format=xml)"`)

// XMLLink finds the XML export link on a list page; it is rebuilt from the
// list ID, so only that ID comes from the page.
func XMLLink(page []byte) (string, error) {
	m := xmlLinkRE.FindAllSubmatch(page, -1)
	if len(m) == 0 {
		return "", ErrNoList
	}

	id := strings.ToLower(string(m[0][2]))
	for _, other := range m[1:] {
		if strings.ToLower(string(other[2])) != id {
			return "", fmt.Errorf("%w: the page links more than one list", ErrInvalid)
		}
	}

	return Origin + "/ExchangeRateWebApp/ExchangeRate/Download?ExchangeRateListID=" + id +
		"&ExchangeRateListTypeName=srednjiKurs&Format=xml", nil
}

type xmlList struct {
	XMLName xml.Name `xml:"Exchange_Rates_List"`
	Header  struct {
		No   string `xml:"No"`
		Date string `xml:"Date"`
		Type string `xml:"Type"`
	} `xml:"header"`
	Items []struct {
		Currency string `xml:"Currency"`
		Unit     string `xml:"Unit"`
		Middle   string `xml:"Middle_Rate"`
	} `xml:"item"`
}

var (
	codeRE = regexp.MustCompile(`^[A-Z]{3}$`)
	rateRE = regexp.MustCompile(`^\d{1,9}(\.\d{1,6})?$`)
)

// Parse reads a middle rate list's XML, checking it thoroughly: anything
// unexpected rejects the whole list.
func Parse(data []byte) (models.RateList, error) {
	var x xmlList
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	if err := dec.Decode(&x); err != nil {
		return models.RateList{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	if x.Header.Type != "srednjiKurs" {
		return models.RateList{}, fmt.Errorf("%w: type %q", ErrInvalid, x.Header.Type)
	}

	no, err := strconv.Atoi(strings.TrimSpace(x.Header.No))
	if err != nil || no <= 0 || no > 400 {
		return models.RateList{}, fmt.Errorf("%w: number %q", ErrInvalid, x.Header.No)
	}

	date, err := time.Parse("02.01.2006", strings.TrimSpace(x.Header.Date))
	if err != nil {
		return models.RateList{}, fmt.Errorf("%w: date %q", ErrInvalid, x.Header.Date)
	}

	list := models.RateList{No: no, Date: date, Rates: map[string]models.Rate{}}
	for _, it := range x.Items {
		cur := strings.TrimSpace(it.Currency)
		unit, uerr := strconv.Atoi(strings.TrimSpace(it.Unit))
		mid := strings.TrimSpace(it.Middle)
		rate, ok := new(big.Rat).SetString(mid)
		switch {
		case !codeRE.MatchString(cur) || cur == "RSD":
			return models.RateList{}, fmt.Errorf("%w: currency %q", ErrInvalid, it.Currency)
		case uerr != nil || (unit != 1 && unit != 10 && unit != 100):
			return models.RateList{}, fmt.Errorf("%w: %s unit %q", ErrInvalid, cur, it.Unit)
		case !rateRE.MatchString(mid) || !ok || rate.Sign() <= 0:
			return models.RateList{}, fmt.Errorf("%w: %s rate %q", ErrInvalid, cur, it.Middle)
		}

		if _, dup := list.Rates[cur]; dup {
			return models.RateList{}, fmt.Errorf("%w: %s twice", ErrInvalid, cur)
		}

		list.Rates[cur] = models.Rate{Unit: unit, Middle: rate}
	}

	for _, need := range []string{"EUR", "USD"} {
		if _, ok := list.Rates[need]; !ok {
			return models.RateList{}, fmt.Errorf("%w: no %s rate", ErrInvalid, need)
		}
	}

	return list, nil
}
