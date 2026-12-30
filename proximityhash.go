package proximityhash

import (
	"fmt"
	"math"

	"github.com/mmcloughlin/geohash"
)

const (
	earthRadiusMeters = 6371000.0
	degToRad          = math.Pi / 180.0
	radToDeg          = 180.0 / math.Pi
)

func clampFloat64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func normalizeLatLon(lat, lon float64) (float64, float64) {
	lat = math.Mod(lat, 360.0)
	if lat > 180.0 {
		lat -= 360.0
	} else if lat < -180.0 {
		lat += 360.0
	}
	if lat > 90.0 {
		lat = 180.0 - lat
		lon += 180.0
	} else if lat < -90.0 {
		lat = -180.0 - lat
		lon += 180.0
	}

	lon = math.Mod(lon+180.0, 360.0)
	if lon < 0 {
		lon += 360.0
	}
	lon -= 180.0
	if lon >= 180.0 {
		lon = -180.0
	}
	return lat, lon
}

func degToLatRad(latDeg float64) float64 {
	if latDeg >= 90.0 {
		return math.Pi / 2.0
	}
	if latDeg <= -90.0 {
		return -math.Pi / 2.0
	}
	return latDeg * degToRad
}

func cosLatRad(latRad float64) float64 {
	if latRad >= math.Pi/2.0 || latRad <= -math.Pi/2.0 {
		return 0.0
	}
	return math.Cos(latRad)
}

func haversineWithLon(lat0Rad, cosLat0, latRad, sinHalfDLonSq float64) float64 {
	s := math.Sin((latRad - lat0Rad) / 2.0)
	return s*s + cosLat0*cosLatRad(latRad)*sinHalfDLonSq
}

func circLonDistDeg(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 180.0 {
		return 360.0 - d
	}
	return d
}

// rowMaxDLonRad returns the maximum longitude half-width (in radians) at which
// a circle of angular radius angRad centered at lat0Rad intersects [cMinLatRad, cMaxLatRad].
func rowMaxDLonRad(lat0Rad, sinLat0, cosLat0, angRad, maxH, cMinLatRad, cMaxLatRad float64) (float64, bool) {
	nearLat := clampFloat64(lat0Rad, cMinLatRad, cMaxLatRad)
	sNear := math.Sin((nearLat - lat0Rad) / 2.0)
	if sNear*sNear > maxH {
		return 0, false
	}
	if angRad >= math.Pi || cosLat0 == 0 {
		return math.Pi, true
	}

	hMaxAtLat := func(phi float64) float64 {
		s := math.Sin((phi - lat0Rad) / 2.0)
		num := maxH - s*s
		if num < 0 {
			return -1
		}
		cosPhi := cosLatRad(phi)
		if cosPhi == 0 {
			return 1
		}
		return num / (cosLat0 * cosPhi)
	}

	var hVal float64
	if angRad >= math.Pi/2.0 {
		hMin := hMaxAtLat(cMinLatRad)
		hMax := hMaxAtLat(cMaxLatRad)
		if hMin > hMax {
			hVal = hMin
		} else {
			hVal = hMax
		}
	} else {
		colat := math.Pi/2.0 - math.Abs(lat0Rad)
		if colat <= angRad {
			if lat0Rad >= 0 {
				hVal = hMaxAtLat(cMaxLatRad)
			} else {
				hVal = hMaxAtLat(cMinLatRad)
			}
		} else {
			prod := math.Sin(colat-angRad) * math.Sin(colat+angRad)
			if prod < 0 {
				prod = 0
			}
			latCrit := math.Atan2(math.Abs(sinLat0), math.Sqrt(prod))
			if lat0Rad < 0 {
				latCrit = -latCrit
			}
			phiOpt := clampFloat64(latCrit, cMinLatRad, cMaxLatRad)
			hVal = hMaxAtLat(phiOpt)
		}
	}

	if hVal >= 1.0 {
		return math.Pi, true
	}
	if hVal <= 0.0 {
		return 0.0, true
	}
	return 2.0 * math.Asin(math.Sqrt(hVal)), true
}

// cellMinHaversine returns the minimum spherical haversine value sin^2(d/(2R))
// between (lat0Rad, lon0Deg) and the cell [cMinLatRad, cMaxLatRad] x [cMinLonDeg, cMaxLonDeg].
func cellMinHaversine(lat0Rad, sinLat0, cosLat0, lon0Deg, cMinLatRad, cMaxLatRad, cMinLonDeg, cMaxLonDeg float64) float64 {
	var dLonDeg float64
	if lon0Deg < cMinLonDeg || lon0Deg > cMaxLonDeg {
		dMin := circLonDistDeg(lon0Deg, cMinLonDeg)
		dMax := circLonDistDeg(lon0Deg, cMaxLonDeg)
		if dMin < dMax {
			dLonDeg = dMin
		} else {
			dLonDeg = dMax
		}
	}

	if dLonDeg == 0 {
		nearLat := clampFloat64(lat0Rad, cMinLatRad, cMaxLatRad)
		s := math.Sin((nearLat - lat0Rad) / 2.0)
		return s * s
	}

	dLonRad := dLonDeg * degToRad
	sinHalfDLon := math.Sin(dLonRad / 2.0)
	sinHalfDLonSq := sinHalfDLon * sinHalfDLon

	if dLonDeg < 90.0 {
		latStar := math.Atan2(sinLat0, cosLat0*math.Cos(dLonRad))
		nearLat := clampFloat64(latStar, cMinLatRad, cMaxLatRad)
		return haversineWithLon(lat0Rad, cosLat0, nearLat, sinHalfDLonSq)
	}

	hMin := haversineWithLon(lat0Rad, cosLat0, cMinLatRad, sinHalfDLonSq)
	hMax := haversineWithLon(lat0Rad, cosLat0, cMaxLatRad, sinHalfDLonSq)
	if hMin < hMax {
		return hMin
	}
	return hMax
}

func spreadBits(x uint32) uint64 {
	X := uint64(x)
	X = (X | (X << 16)) & 0x0000ffff0000ffff
	X = (X | (X << 8)) & 0x00ff00ff00ff00ff
	X = (X | (X << 4)) & 0x0f0f0f0f0f0f0f0f
	X = (X | (X << 2)) & 0x3333333333333333
	X = (X | (X << 1)) & 0x5555555555555555
	return X
}

// CreateGeohash returns the deduplicated list of geohash codes that intersect
// the circle centered at (latitude, longitude) with the given radius in meters.
func CreateGeohash(latitude, longitude, radius float64, precision uint) []string {
	if precision > 12 || precision == 0 {
		panic(fmt.Errorf("invalid precision:%d", precision))
	}
	if radius <= 0 || math.IsNaN(latitude) || math.IsNaN(longitude) || math.IsNaN(radius) ||
		math.IsInf(latitude, 0) || math.IsInf(longitude, 0) || math.IsInf(radius, 0) {
		return nil
	}

	latitude, longitude = normalizeLatLon(latitude, longitude)

	bits := 5 * precision
	latBits := bits / 2
	lngBits := bits - latBits
	numRows := int64(1) << latBits
	numCols := int64(1) << lngBits
	latStep := math.Ldexp(180.0, -int(latBits))
	lonStep := math.Ldexp(360.0, -int(lngBits))

	angRad := radius / earthRadiusMeters
	if angRad > math.Pi {
		angRad = math.Pi
	}
	angDeg := angRad * radToDeg

	lat0Rad := degToLatRad(latitude)
	sinLat0 := math.Sin(lat0Rad)
	cosLat0 := cosLatRad(lat0Rad)
	sinHalfAng := math.Sin(angRad / 2.0)
	maxH := sinHalfAng * sinHalfAng

	minLat := latitude - angDeg
	if minLat < -90.0 {
		minLat = -90.0
	}
	maxLat := latitude + angDeg
	if maxLat > 90.0 {
		maxLat = 90.0
	}

	rowMin := int64(math.Floor((minLat+90.0)/latStep)) - 1
	if rowMin < 0 {
		rowMin = 0
	}
	rowMax := int64(math.Floor((maxLat+90.0)/latStep)) + 1
	if rowMax >= numRows {
		rowMax = numRows - 1
	}

	latShift := uint(32 - latBits)
	lngShift := uint(32 - lngBits)
	hashShift := uint(64 - bits)

	geohashes := make([]string, 0, 128)
	for row := rowMin; row <= rowMax; row++ {
		cMinLat := -90.0 + float64(row)*latStep
		cMaxLat := cMinLat + latStep
		if row == numRows-1 {
			cMaxLat = 90.0
		}
		cMinLatRad := degToLatRad(cMinLat)
		cMaxLatRad := degToLatRad(cMaxLat)

		dLonRad, ok := rowMaxDLonRad(lat0Rad, sinLat0, cosLat0, angRad, maxH, cMinLatRad, cMaxLatRad)
		if !ok {
			continue
		}

		var colStart, colEnd int64
		if dLonRad >= math.Pi {
			colStart = 0
			colEnd = numCols - 1
		} else {
			dLonDeg := dLonRad * radToDeg
			colStart = int64(math.Floor((longitude-dLonDeg+180.0)/lonStep)) - 1
			colEnd = int64(math.Floor((longitude+dLonDeg+180.0)/lonStep)) + 1
			if colEnd-colStart+1 >= numCols {
				colStart = 0
				colEnd = numCols - 1
			}
		}

		spreadLat := spreadBits(uint32(row) << latShift)
		for c := colStart; c <= colEnd; c++ {
			col := c % numCols
			if col < 0 {
				col += numCols
			}
			cMinLon := -180.0 + float64(col)*lonStep
			cMaxLon := cMinLon + lonStep
			if col == numCols-1 {
				cMaxLon = 180.0
			}
			if cellMinHaversine(lat0Rad, sinLat0, cosLat0, longitude, cMinLatRad, cMaxLatRad, cMinLon, cMaxLon) <= maxH {
				inthash := (spreadLat | (spreadBits(uint32(col)<<lngShift) << 1)) >> hashShift
				geohashes = append(geohashes, geohash.ConvertIntToString(inthash, precision))
			}
		}
	}
	return geohashes
}

/*
# Combination generator for a given geohash at the next level
def get_combinations(string):
base32 = ["0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "b", "c", "d", "e", "f", "g", "h", "j", "k", "m",
"n", "p", "q", "r", "s", "t", "u", "v", "w", "x", "y", "z"]
return [string + "{0}".format(i) for i in base32]
*/
var base32 = []string{
	"0", "1", "2", "3", "4", "5", "6", "7", "8", "9",
	"b", "c", "d", "e", "f", "g", "h", "j", "k", "m", "n",
	"p", "q", "r", "s", "t", "u", "v", "w", "x", "y", "z",
}

func GenNextPrecisionGeoHashCode(hashCode string) (results []string) {
	for _, char := range base32 {
		results = append(results, hashCode+char)
	}
	return
}

// CompressGeoHash merge geohash code as far as possible,
// minPrecision: minimum length of geohash code after merge
// cutoffPrecision: cutoff precision geohash codes that can't be merged
func CompressGeoHash(codes []string, minPrecision, cutoffPrecision int) []string {
	PanicIf(minPrecision < 1 || minPrecision > 12, "need 0 < minPrecision <= 12")
	PanicIf(cutoffPrecision < 1 || cutoffPrecision > 12, "need 0 < cutoffPrecision <= 12")

	if len(codes) == 0 {
		return codes
	}

	codeLevelMax := 0
	codesMap := map[string]struct{}{} // map<code, finalResult>
	for _, code := range codes {
		codesMap[code] = struct{}{}
		codeLevelMax = MaxInt(len(code), codeLevelMax)
	}

	if codeLevelMax <= minPrecision {
		return codes
	}
	cutoffPrecision = MinInt(codeLevelMax, cutoffPrecision)

	resultMap := map[string]struct{}{}

	// try compress from maxLevel to maxLevel-1 level util minPrecision reached
	for targetPrecision := codeLevelMax - 1; targetPrecision >= minPrecision && len(codesMap) >= 32; targetPrecision-- {

		candidatePrecision := targetPrecision + 1
		targetPrecisionData := map[string][]string{}

		for code := range codesMap {
			if codeLen := len(code); codeLen == candidatePrecision {
				shorterCode := code[:targetPrecision]
				targetPrecisionData[shorterCode] = append(targetPrecisionData[shorterCode], code)
			} else if codeLen > candidatePrecision {
				delete(codesMap, code)
				if codeLen > cutoffPrecision {
					code = code[:cutoffPrecision]
				}
				resultMap[code] = struct{}{}
			}
		}

		// if shortCode has a 32 subset geohash code,
		// it's meaning can merge into a bigger one
		for targetPrecisionCode, subSetCodes := range targetPrecisionData {
			canMerge := len(subSetCodes) >= 32
			if canMerge {
				codesMap[targetPrecisionCode] = struct{}{}
			}

			for _, code := range subSetCodes {
				delete(codesMap, code)

				if !canMerge {
					if len(code) > cutoffPrecision {
						code = code[:cutoffPrecision]
					}
					resultMap[code] = struct{}{}
				}
			}
		}
	}
	for code := range codesMap {
		if len(code) > cutoffPrecision {
			code = code[:cutoffPrecision]
		}
		resultMap[code] = struct{}{}
	}
	results := make([]string, 0, len(codes)/2)
	for code := range resultMap {
		results = append(results, code)
	}
	return results
}

func MinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func MaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func PanicIf(ok bool, ss string, v ...interface{}) {
	if !ok {
		return
	}
	panic(fmt.Errorf(ss, v...))
}
