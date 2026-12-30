package proximityhash

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/mmcloughlin/geohash"
	"github.com/smartystreets/goconvey/convey"
)

func explodeGeoHashCodes(codes []string) (vs []string) {
	for _, code := range codes {
		vs = append(vs, GenNextPrecisionGeoHashCode(code)...)
	}
	return vs
}

func haversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	phi1 := lat1 * degToRad
	phi2 := lat2 * degToRad
	dPhi := (lat2 - lat1) * degToRad
	dLon := (lon2 - lon1) * degToRad
	sLat := math.Sin(dPhi / 2.0)
	sLon := math.Sin(dLon / 2.0)
	h := sLat*sLat + math.Cos(phi1)*math.Cos(phi2)*sLon*sLon
	if h > 1.0 {
		h = 1.0
	}
	return 2.0 * earthRadiusMeters * math.Asin(math.Sqrt(h))
}

func destinationPoint(lat, lon, bearingDeg, distMeters float64) (float64, float64) {
	phi1 := degToLatRad(lat)
	lam1 := lon * degToRad
	brng := bearingDeg * degToRad
	delta := distMeters / earthRadiusMeters

	sinPhi1 := math.Sin(phi1)
	cosPhi1 := cosLatRad(phi1)
	sinDelta := math.Sin(delta)
	cosDelta := math.Cos(delta)

	sinPhi2 := clampFloat64(sinPhi1*cosDelta+cosPhi1*sinDelta*math.Cos(brng), -1.0, 1.0)
	phi2 := math.Asin(sinPhi2)
	y := math.Sin(brng) * sinDelta * cosPhi1
	x := cosDelta - sinPhi1*sinPhi2
	lam2 := lam1 + math.Atan2(y, x)

	return normalizeLatLon(phi2*radToDeg, lam2*radToDeg)
}

func toCodeSet(codes []string) map[string]struct{} {
	set := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		set[c] = struct{}{}
	}
	return set
}

func assertNoDuplicatesAndValid(t *testing.T, codes []string, precision uint) map[string]struct{} {
	t.Helper()
	set := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		if uint(len(c)) != precision {
			t.Fatalf("expected code %q length %d, got %d", c, precision, len(c))
		}
		if err := geohash.Validate(c); err != nil {
			t.Fatalf("invalid geohash %q: %v", c, err)
		}
		if _, exists := set[c]; exists {
			t.Fatalf("duplicate geohash %q", c)
		}
		set[c] = struct{}{}
	}
	return set
}

func coveredByBoxes(codes []string, lat, lon float64) bool {
	lat, lon = normalizeLatLon(lat, lon)
	for _, c := range codes {
		box := geohash.BoundingBox(c)
		if box.Contains(lat, lon) {
			return true
		}
		// Exact pole lies on the boundary of every top/bottom row cell regardless of lon.
		if (lat == 90.0 && box.MaxLat == 90.0) || (lat == -90.0 && box.MinLat == -90.0) {
			return true
		}
	}
	return false
}

func assertCircleCoverageAndExactness(t *testing.T, lat, lon, radius float64, precision uint) {
	t.Helper()
	codes := CreateGeohash(lat, lon, radius, precision)
	assertNoDuplicatesAndValid(t, codes, precision)
	if len(codes) == 0 {
		t.Fatalf("expected non-empty codes for (%v, %v, %v, %d)", lat, lon, radius, precision)
	}

	nLat, nLon := normalizeLatLon(lat, lon)
	lat0Rad := degToLatRad(nLat)
	sinLat0 := math.Sin(lat0Rad)
	cosLat0 := cosLatRad(lat0Rad)

	// No false positives: every emitted cell's minimum spherical distance <= radius.
	for _, c := range codes {
		box := geohash.BoundingBox(c)
		h := cellMinHaversine(lat0Rad, sinLat0, cosLat0, nLon, degToLatRad(box.MinLat), degToLatRad(box.MaxLat), box.MinLng, box.MaxLng)
		if h > 1.0 {
			h = 1.0
		}
		dist := 2.0 * earthRadiusMeters * math.Asin(math.Sqrt(h))
		if dist > radius+1e-6 {
			t.Fatalf("false positive cell %q at (%v,%v) r=%v p=%d: min dist %.6f > radius", c, lat, lon, radius, precision, dist)
		}
	}

	// No false negatives on interior sample rings + center.
	if !coveredByBoxes(codes, nLat, nLon) {
		t.Fatalf("center (%v, %v) not covered for r=%v p=%d", nLat, nLon, radius, precision)
	}
	fracs := []float64{0.05, 0.25, 0.5, 0.75, 0.95, 0.999}
	for _, f := range fracs {
		d := radius * f
		for az := 0; az < 360; az += 5 {
			pLat, pLon := destinationPoint(nLat, nLon, float64(az), d)
			if !coveredByBoxes(codes, pLat, pLon) {
				t.Fatalf("point (%v, %v) at az=%d d=%v not covered for center=(%v, %v) r=%v p=%d", pLat, pLon, az, d, nLat, nLon, radius, precision)
			}
		}
	}
}

func TestCreateGeohash(t *testing.T) {
	convey.Convey("test basic Beijing circle", t, func() {
		lat, lon := 40.027400, 116.334255
		ids := CreateGeohash(lat, lon, 100, 8)
		set := assertNoDuplicatesAndValid(t, ids, 8)
		center := geohash.EncodeWithPrecision(lat, lon, 8)
		convey.So(set, convey.ShouldContainKey, center)
		convey.So(strings.HasPrefix(center, "wx4e"), convey.ShouldBeTrue)
		assertCircleCoverageAndExactness(t, lat, lon, 100, 8)
	})
}

func TestCreateGeohashHighLatitude(t *testing.T) {
	codes := CreateGeohash(80.0, 0.0, 10000, 5)
	set := assertNoDuplicatesAndValid(t, codes, 5)
	center := geohash.EncodeWithPrecision(80.0, 0.0, 5)
	if center != "un0p0" {
		t.Fatalf("unexpected center geohash: %q", center)
	}
	if _, ok := set[center]; !ok {
		t.Fatalf("CreateGeohash(80, 0, 10000, 5) missing center cell %q", center)
	}

	assertCircleCoverageAndExactness(t, 80.0, 0.0, 10000, 5)
	assertCircleCoverageAndExactness(t, -80.0, 0.0, 10000, 5)
	assertCircleCoverageAndExactness(t, 75.5, 25.3, 500, 7)
}

func TestCreateGeohashPolesAndCrossPole(t *testing.T) {
	t.Run("north pole", func(t *testing.T) {
		codes := CreateGeohash(90.0, 0.0, 10000, 5)
		assertNoDuplicatesAndValid(t, codes, 5)
		for _, c := range codes {
			box := geohash.BoundingBox(c)
			if box.MinLat <= 89.0 {
				t.Fatalf("unexpected non-north-polar cell %q: MinLat=%v", c, box.MinLat)
			}
		}
		assertCircleCoverageAndExactness(t, 90.0, 0.0, 10000, 5)
	})

	t.Run("south pole", func(t *testing.T) {
		codes := CreateGeohash(-90.0, 0.0, 10000, 5)
		assertNoDuplicatesAndValid(t, codes, 5)
		for _, c := range codes {
			box := geohash.BoundingBox(c)
			if box.MaxLat >= -89.0 {
				t.Fatalf("unexpected non-south-polar cell %q: MaxLat=%v", c, box.MaxLat)
			}
		}
		assertCircleCoverageAndExactness(t, -90.0, 0.0, 10000, 5)
	})

	t.Run("near north pole cross-pole", func(t *testing.T) {
		codes := CreateGeohash(89.95, 0.0, 20000, 5)
		assertNoDuplicatesAndValid(t, codes, 5)
		for _, c := range codes {
			box := geohash.BoundingBox(c)
			if box.MinLat <= 89.0 {
				t.Fatalf("unexpected anti-hemisphere/far cell %q: MinLat=%v", c, box.MinLat)
			}
		}
		for _, pt := range [][2]float64{{89.90, 180.0}, {89.92, -135.0}} {
			if !coveredByBoxes(codes, pt[0], pt[1]) {
				t.Fatalf("expected cross-pole point %v to be covered", pt)
			}
		}
		if coveredByBoxes(codes, 89.80, 180.0) {
			t.Fatalf("expected out-of-radius point (89.80, 180.0) not to be covered")
		}
		assertCircleCoverageAndExactness(t, 89.95, 0.0, 20000, 5)
	})

	t.Run("near south pole cross-pole", func(t *testing.T) {
		codes := CreateGeohash(-89.95, 0.0, 20000, 5)
		assertNoDuplicatesAndValid(t, codes, 5)
		for _, c := range codes {
			box := geohash.BoundingBox(c)
			if box.MaxLat >= -89.0 {
				t.Fatalf("unexpected anti-hemisphere/far cell %q: MaxLat=%v", c, box.MaxLat)
			}
		}
		for _, pt := range [][2]float64{{-89.90, 180.0}, {-89.92, -135.0}} {
			if !coveredByBoxes(codes, pt[0], pt[1]) {
				t.Fatalf("expected cross-pole point %v to be covered", pt)
			}
		}
		if coveredByBoxes(codes, -89.80, 180.0) {
			t.Fatalf("expected out-of-radius point (-89.80, 180.0) not to be covered")
		}
		assertCircleCoverageAndExactness(t, -89.95, 0.0, 20000, 5)
	})
}

func assertMirrorSymmetry(t *testing.T, lat, absLon, radius float64, precision uint) {
	t.Helper()
	west := CreateGeohash(lat, -absLon, radius, precision)
	east := CreateGeohash(lat, absLon, radius, precision)
	assertNoDuplicatesAndValid(t, west, precision)
	assertNoDuplicatesAndValid(t, east, precision)
	if len(west) != len(east) {
		t.Fatalf("mirror asymmetry for lat=%v lon=±%v r=%v p=%d: len(west)=%d len(east)=%d", lat, absLon, radius, precision, len(west), len(east))
	}

	eastBoxes := make([]geohash.Box, len(east))
	for i, c := range east {
		eastBoxes[i] = geohash.BoundingBox(c)
	}
	const tol = 1e-9
	for _, cw := range west {
		bw := geohash.BoundingBox(cw)
		matched := false
		for _, be := range eastBoxes {
			if math.Abs(bw.MinLat-be.MinLat) < tol &&
				math.Abs(bw.MaxLat-be.MaxLat) < tol &&
				math.Abs(-bw.MaxLng-be.MinLng) < tol &&
				math.Abs(-bw.MinLng-be.MaxLng) < tol {
				matched = true
				break
			}
		}
		if !matched {
			t.Fatalf("no mirror cell for %q (%+v) at lat=%v lon=±%v r=%v p=%d", cw, bw, lat, absLon, radius, precision)
		}
	}
}

func TestCreateGeohashAntimeridianAndSymmetry(t *testing.T) {
	for _, p := range []uint{4, 5} {
		codes := CreateGeohash(0.0, -179.9, 50000, p)
		set := assertNoDuplicatesAndValid(t, codes, p)
		for _, pt := range [][2]float64{{0.0, 179.8}, {0.0, 179.95}, {0.0, -179.9}} {
			want := geohash.EncodeWithPrecision(pt[0], pt[1], p)
			if _, ok := set[want]; !ok {
				t.Fatalf("p=%d missing expected antimeridian cell %q for %v", p, want, pt)
			}
		}
		if p == 5 {
			for _, bogus := range []string{"xbp80", "xbp2p"} {
				if _, ok := set[bogus]; ok {
					t.Fatalf("p=5 unexpectedly contains bogus out-of-circle cell %q", bogus)
				}
			}
		}
		assertCircleCoverageAndExactness(t, 0.0, -179.9, 50000, p)
		assertMirrorSymmetry(t, 0.0, 179.9, 50000, p)
	}
	assertMirrorSymmetry(t, 70.0, 179.8, 20000, 5)
}

func TestCreateGeohashPrecisionRoundTrip(t *testing.T) {
	for p := uint(1); p <= 12; p++ {
		radius := 1.0
		if p <= 3 {
			radius = 500000.0
		} else if p <= 6 {
			radius = 5000.0
		} else if p <= 9 {
			radius = 50.0
		}
		codes := CreateGeohash(48.858156, 2.294776, radius, p)
		assertNoDuplicatesAndValid(t, codes, p)
		if len(codes) == 0 {
			t.Fatalf("precision %d returned empty result", p)
		}
		for _, c := range codes {
			box := geohash.BoundingBox(c)
			cLat, cLon := box.Center()
			re := geohash.EncodeWithPrecision(cLat, cLon, p)
			if re != c {
				t.Fatalf("precision %d round-trip mismatch: got %q, re-encoded %q", p, c, re)
			}
		}
	}
}

func TestCreateGeohashMeridianCurvature(t *testing.T) {
	codes := CreateGeohash(80.0, 0.0, 560000, 3)
	assertNoDuplicatesAndValid(t, codes, 3)
	d := haversineDistance(80.0, 0.0, 81.32, 30.0)
	if d > 560000 {
		t.Fatalf("test assumption broken: distance=%v > 560000", d)
	}
	if !coveredByBoxes(codes, 81.32, 30.0) {
		t.Fatalf("expected (81.32, 30.0) (dist=%.1fm) to be covered by 560km circle at (80, 0)", d)
	}
	assertCircleCoverageAndExactness(t, 80.0, 0.0, 560000, 3)
}

func TestCreateGeohashEdgeCasesAndCompress(t *testing.T) {
	for _, p := range []uint{0, 13} {
		func(prec uint) {
			defer func() {
				if r := recover(); r == nil {
					t.Fatalf("expected panic for invalid precision %d", prec)
				}
			}()
			CreateGeohash(0, 0, 1000, prec)
		}(p)
	}

	if got := CreateGeohash(0, 0, 0, 5); len(got) != 0 {
		t.Fatalf("expected empty for radius=0, got %d", len(got))
	}
	if got := CreateGeohash(0, 0, -10, 5); len(got) != 0 {
		t.Fatalf("expected empty for negative radius, got %d", len(got))
	}
	nan := math.NaN()
	posInf := math.Inf(1)
	negInf := math.Inf(-1)
	for _, tc := range [][3]float64{
		{nan, 0, 1000}, {0, nan, 1000}, {0, 0, nan},
		{posInf, 0, 1000}, {0, negInf, 1000}, {0, 0, posInf},
	} {
		if got := CreateGeohash(tc[0], tc[1], tc[2], 5); len(got) != 0 {
			t.Fatalf("expected empty for %v, got %d", tc, len(got))
		}
	}

	// Longitude wrapping equivalence.
	s1 := toCodeSet(CreateGeohash(0.0, -539.9, 50000, 5))
	s2 := toCodeSet(CreateGeohash(0.0, -179.9, 50000, 5))
	if len(s1) != len(s2) {
		t.Fatalf("lon wrap mismatch: %d vs %d", len(s1), len(s2))
	}
	for k := range s1 {
		if _, ok := s2[k]; !ok {
			t.Fatalf("lon wrap mismatch: missing %q", k)
		}
	}

	s3 := toCodeSet(CreateGeohash(10.0, 180.0, 20000, 5))
	s4 := toCodeSet(CreateGeohash(10.0, -180.0, 20000, 5))
	if len(s3) != len(s4) {
		t.Fatalf("180/-180 wrap mismatch: %d vs %d", len(s3), len(s4))
	}
	for k := range s3 {
		if _, ok := s4[k]; !ok {
			t.Fatalf("180/-180 wrap mismatch: missing %q", k)
		}
	}

	// Large circle (> hemisphere) and full globe.
	assertCircleCoverageAndExactness(t, 20.0, 10.0, 15000000, 1)
	globe := CreateGeohash(0.0, 0.0, 25000000, 1)
	assertNoDuplicatesAndValid(t, globe, 1)
	if len(globe) != 32 {
		t.Fatalf("expected 32 precision-1 cells for full globe, got %d", len(globe))
	}

	// CompressGeoHash integration.
	for _, tc := range []struct {
		lat, lon, r float64
		p           uint
		minP, maxP  int
	}{
		{48.858156, 2.294776, 2000, 7, 3, 7},
		{90.0, 0.0, 10000, 5, 1, 5},
	} {
		orig := CreateGeohash(tc.lat, tc.lon, tc.r, tc.p)
		comp := CompressGeoHash(orig, tc.minP, tc.maxP)
		if len(comp) == 0 {
			t.Fatalf("CompressGeoHash returned empty for %+v", tc)
		}
		for _, o := range orig {
			found := false
			for _, c := range comp {
				if strings.HasPrefix(o, c) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("original code %q not covered by compressed result for %+v", o, tc)
			}
		}
	}
}

func TestCompressGeoHash(t *testing.T) {
	convey.Convey("test compression", t, func() {
		initCode := "wx4g0"
		codes := GenNextPrecisionGeoHashCode(initCode)
		codesNextLevel1 := explodeGeoHashCodes(codes)
		codesNextLevel2 := explodeGeoHashCodes(codesNextLevel1)

		codesNextLevel2 = append(codesNextLevel2, "wx4g1xwc")

		results := CompressGeoHash(codesNextLevel2, 5, 8)
		fmt.Println("result:", results)
		convey.So(len(results), convey.ShouldEqual, 2)
		convey.So(results, convey.ShouldContain, initCode)
		convey.So(results, convey.ShouldContain, "wx4g1xwc")
	})

	convey.Convey("test merge", t, func() {
		results := []string{"tdnu2"}
		combinations := []string{
			"tdnu20", "tdnu21", "tdnu22", "tdnu23", "tdnu24", "tdnu25", "tdnu26", "tdnu27",
			"tdnu28", "tdnu29", "tdnu2b", "tdnu2c", "tdnu2d", "tdnu2e", "tdnu2f", "tdnu2g",
			"tdnu2h", "tdnu2j", "tdnu2k", "tdnu2m", "tdnu2n", "tdnu2p", "tdnu2q", "tdnu2r",
			"tdnu2s", "tdnu2t", "tdnu2u", "tdnu2v", "tdnu2w", "tdnu2x", "tdnu2y", "tdnu2z",
		}
		res := CompressGeoHash(combinations, 3, 7)
		fmt.Println("result:", res)
		convey.So(res, convey.ShouldResemble, results)
	})

	convey.Convey("test cut off", t, func() {
		combinations := []string{
			"tdnu20", "tdnu21", "tdnu22", "tdnu23", "tdnu24", "tdnu25", "tdnu26", "tdnu27",
			"tdnu28", "tdnu29", "tdnu2b", "tdnu2c", "tdnu2d", "tdnu2e", "tdnu2f", "tdnu2g",
			"tdnu2h", "tdnu2j", "tdnu2k", "tdnu2m", "tdnu2n", "tdnu2p", "tdnu2q", "tdnu2r",
			"tdnu2s", "tdnu2t", "tdnu2u", "tdnu2v", "tdnu2w", "tdnu2x", "tdnu2y", "tdnu2z",
			"tdnu2z",   // duplicate
			"wx4g1xwc"} // should be cutoff

		res := CompressGeoHash(combinations, 3, 7)
		fmt.Println("result:", res)
		convey.So(len(res), convey.ShouldEqual, 2)
		convey.So(res, convey.ShouldContain, "tdnu2")
		convey.So(res, convey.ShouldContain, "wx4g1xw")
	})
}
