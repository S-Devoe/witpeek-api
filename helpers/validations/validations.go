package validations

import "net/url"

func IsValidURL(s string) bool {
	parsedURL, err := url.ParseRequestURI(s)
	if err != nil {
		return false
	}
	// ensure URL has a valid scheme like http or https
	if parsedURL.Scheme != "https" {
		return false
	}
	//  ensure URL has a host
	if parsedURL.Host == "" {
		return false
	}
	return true
}
