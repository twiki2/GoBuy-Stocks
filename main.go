package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"
	"github.com/gocolly/colly"
)

const interval int = 35

func main() {
	// Create a schedule that triggers every 30 seconds
	schedule := time.NewTicker(time.Duration(interval) * time.Second)
	defer schedule.Stop() // Stop the schedule when done

	// Run the task immediately at the start
	fmt.Println("-------------START---------------")
	executeTask()

	// Loop to run the task every time the schedule ticks
	for range schedule.C {
		fmt.Printf("-------------%d seconds---------------\n", interval)
		executeTask()
	}
}

func executeTask() {
	// Read tickers from the file
	tickers, err := ReadTickersFromFile("tickers.txt")
	if err != nil {
		log.Fatalf("Error reading tickers: %v", err)
	}
	
	// Create a semaphore to limit concurrent requests (max 2 at a time)
	semaphore := make(chan struct{}, 2)
	var wg sync.WaitGroup
	
	for _, tickerSymbol := range tickers {
		wg.Add(1)
		go func(ticker string) {
			defer wg.Done()
			// Acquire semaphore
			semaphore <- struct{}{}
			defer func() { <-semaphore }() // Release semaphore
			
			Printtickers(ticker)
		}(tickerSymbol)
	}
	
	wg.Wait()
}

func Printtickers(tickerSymbol string) {
	// Get the current timestamp from the utility package
	currentTime := GetCurrentTimestamp()
	// Scrape the stock data using the scraper package
	stockData := ScrapeStockData(tickerSymbol)
	
	// Only print if we actually got data
	if len(stockData) > 0 {
		// Print the timestamp and stock data
		fmt.Printf("Stock Data for %s:\n%s\n", tickerSymbol, currentTime)
		for key, value := range stockData {
			fmt.Printf("%s: %s\n", key, value)
		}
		fmt.Println("----------------------------")
	}
}


// GetCurrentTimestamp returns the current timestamp in a standard format
func GetCurrentTimestamp() string {
	// Format as YYYY-MM-DD HH:MM:SS
	return time.Now().Format("2006-01-02 15:04:05")
}

// ReadTickersFromFile reads a list of tickers from a file and returns a slice of tickers
func ReadTickersFromFile(filePath string) ([]string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open ticker file: %v", err)
	}
	defer file.Close()

	var tickers []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			tickers = append(tickers, line)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading ticker file: %v", err)
	}

	return tickers, nil
}

// ScrapeStockData is a function that scrapes the stock data for a given ticker symbol
func ScrapeStockData(tickerSymbol string) map[string]string {
	// Initialize the collector with better configuration
	c := colly.NewCollector()
	
	// Set a reasonable timeout (30 seconds)
	c.SetRequestTimeout(30 * time.Second)
	
	// Set a realistic User-Agent to avoid being blocked
	c.UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36"
	
	// Add rate limiting - delay between requests
	c.Limit(&colly.LimitRule{
		DomainGlob:  "*yahoo.com*",
		Parallelism: 1,
		Delay:       2 * time.Second, // 2 second delay between requests
	})
	
	// Create a map to store the scraped data
	stock := make(map[string]string)
	
	// Set up the selectors for regular market data
	regularMarketSelectors := map[string]string{
		"regular_market_price":          fmt.Sprintf(`[data-symbol="%s"][data-field="regularMarketPrice"]`, tickerSymbol),
		"regular_market_change":         fmt.Sprintf(`[data-symbol="%s"][data-field="regularMarketChange"]`, tickerSymbol),
		"regular_market_change_percent": fmt.Sprintf(`[data-symbol="%s"][data-field="regularMarketChangePercent"]`, tickerSymbol),
	}
	
	// Scraping the regular market data
	for key, selector := range regularMarketSelectors {
		c.OnHTML(selector, func(e *colly.HTMLElement) {
			value := strings.TrimSpace(e.Text)
			// Clean up percent values by removing parentheses
			if key == "regular_market_change_percent" {
				value = strings.ReplaceAll(value, "(", "")
				value = strings.ReplaceAll(value, ")", "")
			}
			// Avoid overwriting existing data
			if _, exists := stock[key]; exists {
				return
			}
			// Store the data in the map
			stock[key] = value
		})
	}
	
	// Add retry logic with exponential backoff
	maxRetries := 3
	for i := 0; i < maxRetries; i++ {
		err := c.Visit("https://finance.yahoo.com/quote/" + tickerSymbol)
		if err == nil {
			break // Success, exit retry loop
		}
		
		if i < maxRetries-1 { // Don't sleep on last attempt
			waitTime := time.Duration(i+1) * 2 * time.Second
			fmt.Printf("Retry %d for %s after %v due to error: %v\n", i+1, tickerSymbol, waitTime, err)
			time.Sleep(waitTime)
		} else {
			fmt.Printf("Final error for %s after %d retries: %v\n", tickerSymbol, maxRetries, err)
		}
	}
	
	return stock
}
