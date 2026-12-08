package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	samples, err := SamplePosts()
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(samples)
	for _, tc := range []struct {
		path    string
		status  int
		content string
	}{
		{"/tools/sizing?storage=480", 200, `class="sizing-advanced" open`},
		{"/tools/sizing?storage=480", 200, "/tools/sizing/model?name=FG-201G"},
		{"/tools/sizing/model?name=FG-201G", 200, "<h1>FG-201G</h1>"},
		{"/tools/sizing/model?name=FG%2FFWF-30G", 200, "<h1>FG/FWF-30G</h1>"},
		{"/tools/sizing/model?name=unknown", 404, ""},
		{"/tools/sizing?ipsec_vpn_throughput_512_byte=1", 200, "검색 조건 1 이상"},
		{"/tools/sizing?ipsec_vpn_throughput_512_byte=1", 200, `class="sizing-matched-spec"`},
		{"/tools/sizing", 200, "방화벽 UDP 64B"},
		{"/api/v1/sizing?category=FortiGate&storage=480", 200, "FG-201G"},
		{"/api/v1/sizing?category=FortiSwitch", 400, "유효한 제품군"},
		{"/solutions/tools?q=파생", 200, "전파인증 조회 도구 사용법"},
		{"/solutions/tools/posts/certification-lookup", 200, "도구 열기"},
		{"/healthz", 200, ""},
		{"/", 200, "FortiSOAR"},
		{"/solutions/fortigate?category=guides", 200, "IPsec VPN 연결 점검"},
		{"/solutions/fortigate?q=phase+2", 200, "IPsec VPN 연결 점검"},
		{"/solutions/fortigate?q=체크리스트", 200, "FortiGate 장비 선정 체크리스트"},
		{"/solutions/fortigate?category=sizing&q=phase+2", 200, "일치하는 글이 없습니다"},
		{"/solutions/fortianalyzer", 200, "등록된 글이 없습니다"},
		{"/solutions/fortigate/posts/ipsec-troubleshooting", 200, "Phase 1"},
		{"/tools/certifications?q=FG-3000G-TAA", 200, "R-R-Ftn-FG-3001G"},
		{"/tools/certifications?q=200G", 200, "<li>FG-200G</li>"},
		{"/tools/certifications?q=200G", 200, "R-R-Ftn-FG-201G"},
		{"/tools/certifications?q=FS-", 200, "<h3> 스위치"},
		{"/tools/certifications?q=unlisted", 200, "일치하는 인증 기록이 없습니다"},
		{"/static/site.css", 200, "--accent"},
		{"/solutions/unknown", 404, ""},
		{"/solutions/fortianalyzer/posts/ipsec-troubleshooting", 404, ""},
		{"/api/v1/certifications?number=R-R-ABC-123", 404, ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if response.Code != tc.status || !strings.Contains(response.Body.String(), tc.content) {
				t.Errorf("got status %d, expected %d and content %q", response.Code, tc.status, tc.content)
			}
		})
	}
}
