package posts

// LocalRadius returns the "local area" radius in meters for a given country code.
// The algorithm uses tiered sizing based on country land area/density:
//   - Very small countries (city-states, islands): 25 km
//   - Small countries: 50 km
//   - Medium countries: 100 km
//   - Large countries: 150 km
//   - Default: 75 km
func LocalRadius(countryCode string) float64 {
	// Very small countries / city-states / islands
	verySmall := map[string]bool{
		"SG": true, "MC": true, "VA": true, "MT": true, "BH": true,
		"LU": true, "BN": true, "QA": true, "HK": true, "MO": true,
		"TT": true, "MU": true, "JM": true, "CY": true, "LB": true,
	}
	if verySmall[countryCode] {
		return 25000 // 25 km
	}

	// Small countries
	small := map[string]bool{
		"NL": true, "BE": true, "CH": true, "DK": true, "IL": true,
		"SI": true, "SK": true, "HR": true, "BA": true, "IE": true,
		"AT": true, "CZ": true, "PT": true, "HU": true, "RS": true,
		"RW": true, "BJ": true, "TG": true, "SL": true, "GH": true,
		"SN": true, "GN": true, "BW": true, "LS": true, "SZ": true,
		"GM": true, "GW": true,
	}
	if small[countryCode] {
		return 50000 // 50 km
	}

	// Large countries
	large := map[string]bool{
		"US": true, "CA": true, "RU": true, "CN": true, "BR": true,
		"AU": true, "IN": true, "AR": true, "KZ": true, "DZ": true,
		"CD": true, "SA": true, "MX": true, "ID": true, "SD": true,
		"LY": true, "IR": true, "MN": true, "PE": true, "TD": true,
		"NE": true, "AO": true, "ML": true, "ZA": true, "CO": true,
		"NG": true, "EG": true, "ET": true, "TZ": true, "KE": true,
	}
	if large[countryCode] {
		return 150000 // 150 km
	}

	// Medium countries (default for known countries in Europe, Asia, Africa)
	medium := map[string]bool{
		"DE": true, "FR": true, "ES": true, "IT": true, "GB": true,
		"PL": true, "SE": true, "NO": true, "FI": true, "RO": true,
		"UA": true, "BY": true, "GR": true, "BG": true, "TR": true,
		"JP": true, "KR": true, "TH": true, "VN": true, "MY": true,
		"PH": true, "PK": true, "BD": true, "MM": true, "NP": true,
		"UG": true, "MZ": true, "MG": true, "CM": true, "CI": true,
		"ZW": true, "ZM": true, "MW": true, "SO": true, "CG": true,
	}
	if medium[countryCode] {
		return 100000 // 100 km
	}

	// Default fallback
	return 75000 // 75 km
}
