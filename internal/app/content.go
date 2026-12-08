package app

import (
	"strings"

	"github.com/johnson434/forti-lover-community/internal/posts"
)

type category struct {
	Slug, Name string
}

var categories = []category{
	{"", "전체"}, {"sizing", "사이징"}, {"issues", "이슈"}, {"guides", "가이드"},
}

type solution struct {
	Slug, Name, Description string
}

var solutions = []solution{
	{"fortigate", "FortiGate", "차세대 방화벽과 네트워크 보안"},
	{"fortianalyzer", "FortiAnalyzer", "로그 수집, 분석 및 리포팅"},
	{"fortimanager", "FortiManager", "장비와 보안 정책의 중앙 관리"},
	{"fortisase", "FortiSASE", "클라우드 기반 보안 접속"},
	{"fortisiem", "FortiSIEM", "이벤트 수집 및 상관 분석"},
	{"fortisoar", "FortiSOAR", "보안 운영 플레이북과 자동화"},
	{"tools", "Tools", "직접 만든 도구와 사용법"},
}

func SamplePosts() (posts.Samples, error) {
	entries := posts.Samples{
		{
			Solution: "fortigate", Slug: "sizing-checklist", Category: "sizing",
			Title:        "FortiGate 장비 선정 체크리스트",
			Summary:      "보안 기능, 암호화 트래픽, 세션 수를 기준으로 후보 모델을 좁히는 방법.",
			ReferenceURL: "https://docs.fortinet.com/product/fortigate",
		},
		{
			Solution: "fortigate", Slug: "ipsec-troubleshooting", Category: "guides",
			Title:        "IPsec VPN 연결 점검",
			Summary:      "터널 수립과 터널을 통과하는 트래픽을 순서대로 확인하는 방법.",
			ReferenceURL: "https://docs.fortinet.com/product/fortigate",
		},
		{
			Solution: "tools", Slug: "certification-lookup", Category: "guides",
			Title:        "전파인증 조회 도구 사용법",
			Summary:      "모델명으로 인증번호와 파생 모델을 확인하는 방법.",
			ReferenceURL: "/tools/certifications",
		},
	}
	for i, entry := range entries {
		body, err := files.ReadFile("content/" + entry.Solution + "/" + entry.Slug + ".md")
		if err != nil {
			return nil, err
		}
		entries[i].Body = string(body)
	}
	return entries, nil
}

func categoryName(slug string) string {
	for _, category := range categories {
		if category.Slug == slug {
			return category.Name
		}
	}
	return slug
}

func findSolution(slug string) (solution, bool) {
	for _, product := range solutions {
		if product.Slug == slug {
			return product, true
		}
	}
	return solution{}, false
}

type block struct {
	Image, Alt, Code string
	Heading          string
	Text             string
	Items            []string
}

// articleBlocks supports headings, paragraphs and unordered lists in the bundled articles.
func articleBlocks(body string) []block {
	var blocks []block
	for _, section := range strings.Split(strings.ReplaceAll(strings.TrimSpace(body), "\r\n", "\n"), "\n\n") {
		if strings.HasPrefix(section, "```") && strings.HasSuffix(section, "```") {
			_, code, _ := strings.Cut(section, "\n")
			blocks = append(blocks, block{Code: strings.TrimSuffix(code, "```")})
			continue
		}
		if alt, source, ok := markdownImage(section); ok {
			blocks = append(blocks, block{Image: source, Alt: alt})
			continue
		}
		if heading, ok := strings.CutPrefix(section, "## "); ok {
			blocks = append(blocks, block{Heading: heading})
			continue
		}
		if strings.HasPrefix(section, "- ") {
			var items []string
			for _, line := range strings.Split(section, "\n") {
				items = append(items, strings.TrimPrefix(line, "- "))
			}
			blocks = append(blocks, block{Items: items})
			continue
		}
		blocks = append(blocks, block{Text: section})
	}
	return blocks
}

func markdownImage(line string) (string, string, bool) {
	if !strings.HasPrefix(line, "![") || !strings.HasSuffix(line, ")") {
		return "", "", false
	}
	alt, address, ok := strings.Cut(line[2:len(line)-1], "](")
	if !ok {
		return "", "", false
	}
	id, local := strings.CutPrefix(address, "/media/")
	return alt, address, httpsURL(address) || (local && idPattern.MatchString(id))
}
