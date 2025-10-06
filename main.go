package main

import (
	"fmt"
	"net/http"
	"log"
	"math/rand"
	"strings"
	"time"
	"github.com/PuerkitoBio/goquery" //like jquery
)

// Created by Arshan Mansuri, gituhub.com/arshanss504. Key notes:
// crawling = visiting each url and extracting urls and repeating the same
// untill you have a list of all urls
// scraping = extracting useful info (seodata) from these list of pages

type SeoData struct{
	URL             string
	Title           string
	H1              string
	MetaDescription string
	StatusCode      int
}

type Parser interface{
	GetSeoData(resp *http.Response) (SeoData, error)
}

type DefaultParser struct{
	//empty for implementation
}

var userAgents = []string{
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/61.0.3163.100 Safari/537.36",
	"Mozilla/5.0 (Windows NT 6.1; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/61.0.3163.100 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_12_6) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/61.0.3163.100 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_12_6) AppleWebKit/604.1.38 (KHTML, like Gecko) Version/11.0 Safari/604.1.38",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:56.0) Gecko/20100101 Firefox/56.0",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_13) AppleWebKit/604.1.38 (KHTML, like Gecko) Version/11.0 Safari/604.1.38",
}

func randomUserAgent() string{
	rand.Seed(time.Now().Unix())
	randNum := rand.Int() % len(userAgents)
	return userAgents[randNum]
}

func isSiteMap(urls []string)([]string, []string){
	sitemapFiles := []string{}
	pages := []string{}
	// _  is for ignoring index since in go u cannot declare var uselessly
	// _ is for index, page var takes the value(urls in slices)
	for _, page:= range urls{
		foundSitemap := strings.Contains(page, "xml") //chacks if page is xml or not
		if foundSitemap == true{
			fmt.Println("Found Sitemap", page)
			sitemapFiles = append(sitemapFiles, page)
		} else {
			pages = append(pages, page)
		}
	}
	return sitemapFiles, pages
}


func extractSitemapURLs(startURL string)([]string){
	worklist := make(chan []string) //made a channel of slices
	toCrawl := []string{} //empty slice
	var n int
	n++
	go func() { worklist <- []string{startURL} }() //start the first goroutine (anonymous func syntax is like that)

	for ;n>0;n--{
		list := <-worklist
		for _, link := range list{
			n++
			go func(link string){
				response, err := makeRequest(link)
				if err!= nil{
					log.Printf("Error retrieving URL: %s", link)
				}
				urls, _ := extractURLs(response)
				if err!= nil{
					log.Printf("Error extracting document from response, URL : %s", link)
				}
				sitemapFiles, pages := isSiteMap(urls) //checks if url is another sitemap(just collection of urls) or page
				if sitemapFiles!= nil{
					worklist <- sitemapFiles
				}
				for _, page := range pages {
					toCrawl = append(toCrawl, page)
				}
			}(link)
		}
	}

	//list of all pages(urls) with data. Sitemaps are basically list of urls themselves(xml file)
	return toCrawl
}

func makeRequest(url string)(*http.Response, error){
	client := http.Client{
		Timeout: 10*time.Second,
	}
	req, err := http.NewRequest("GET", url, nil)
	req.Header.Set("user-agent", randomUserAgent())
	if err!= nil{
		return nil, err
	}
	res, err := client.Do(req)
	if err!=nil {
		return nil, err
	}
	return res, nil
}

// crawl all collected pages(urls), get response and parse it to get seo data.
// limited the no of goroutines by concurrency int

func scrapeURLs(urls []string, parser Parser, concurrency int)([]SeoData){
	tokens := make(chan struct{}, concurrency) //control channel size
	var n int
	n++
	worklist := make(chan []string)
	results := []SeoData{}

	go func(){ worklist <- urls}()

	for ; n>0; n--{
		list := <- worklist
		for _, url := range list{
			if url != ""{
				n++
				go func(url string, token chan struct{}){
					log.Printf("Requesting URL: %s", url)
					res, err := scrapePage(url, tokens, parser)
					if err!= nil{
						log.Printf("Encountered error, URL: %s", url)
					} else{
						results = append(results, res)
					}
					worklist <- []string{} //send empty to keep loop alive
				}(url, tokens) //para in goroutine
			}
		}
	}
	return results
}

func extractURLs(response *http.Response)([]string, error){
	doc, err := goquery.NewDocumentFromResponse(response) //creates a doc from http res/xml
	if err!= nil{
		return nil, err
	}
	results := []string{}
	sel := doc.Find("loc") // in xml sitemaps, urls are wrapped inside <loc> tag
	for i := range sel.Nodes{
		loc:=sel.Eq(i)
		result := loc.Text() //extracts url text
		results = append(results, result)
	}
	return results, nil
}

func scrapePage(url string, token chan struct{}, parser Parser)(SeoData, error){
	res, err := crawlPage(url, token)
	if err!= nil{
		return SeoData{}, err
	}
	data, err := parser.GetSeoData(res)
	if err!= nil{
		return SeoData{}, err
	}
	return data, nil
}

func crawlPage(url string, tokens chan struct{})(*http.Response, error){
	tokens <- struct{}{}
	resp, err :=  makeRequest(url)
	<- tokens
	if err!= nil{
		return nil, err
	}
	return resp, err
}

// concrete implementation of the default parser
func (d DefaultParser) GetSeoData(resp *http.Response)(SeoData, error){
	doc, err := goquery.NewDocumentFromResponse(resp)
	if err != nil {
		return SeoData{}, err
	}
	result := SeoData{}
	result.URL = resp.Request.URL.String()
	result.StatusCode = resp.StatusCode
	result.Title = doc.Find("title").First().Text()
	result.H1 = doc.Find("h1").First().Text()
	result.MetaDescription, _ = doc.Find("meta[name^=description]").Attr("content")
	// we use _ here to get the error got in find()
	return result, nil
}

func ScrapeSitemap (url string, parser Parser, concurrency int)([]SeoData){
	results := extractSitemapURLs(url)
	res := scrapeURLs(results, parser, concurrency)
	return res
}


func main(){

	start := time.Now()
	defer func(){
		elapsed := time.Since(start)
		fmt.Printf("Time taken : %v", elapsed)
	}()
	
	//var rate int
	//fmt.Scan(&rate)

	p := DefaultParser{}
	results := ScrapeSitemap("https://www.rocktherankings.com/sitemap.xml", p, 50) // we can control the rate of concurrency here
	for _, res := range results{
		fmt.Println(res)
	}
	
} // no return 0 in golang main func in no return type