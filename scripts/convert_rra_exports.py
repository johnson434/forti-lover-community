"""Convert the HTML-based XLS exports from RRA into one JSON catalog."""

import argparse
import json
from html.parser import HTMLParser
from pathlib import Path

HEADERS = (
    "번호", "상호", "기자재명칭", "모델명", "제조국가",
    "인증 연월일", "인증 상태", "인증번호", "제조자", "파생모델명",
)
KEYS = (
    "sourceRow", "applicant", "productName", "baseModel", "manufacturingCountry",
    "certificationDate", "certificationStatus", "certificationNumber",
    "manufacturer", "derivativeModels",
)


class ExportTable(HTMLParser):
    def __init__(self):
        super().__init__()
        self.rows = []
        self.cell = None

    def handle_starttag(self, tag, attrs):
        if tag == "tr":
            self.rows.append([])
        elif tag in ("th", "td"):
            self.cell = []
        elif tag == "br" and self.cell is not None:
            self.cell.append("\n")

    def handle_endtag(self, tag):
        if tag in ("th", "td") and self.cell is not None:
            self.rows[-1].append("".join(self.cell).strip())
            self.cell = None

    def handle_data(self, data):
        if self.cell is not None:
            self.cell.append(data)


def read_export(path):
    raw = path.read_bytes()
    try:
        html = raw.decode("utf-8-sig")
    except UnicodeDecodeError:
        html = raw.decode("cp949")
    table = ExportTable()
    table.feed(html)
    table.close()
    if not table.rows or tuple(table.rows[0]) != HEADERS:
        raise ValueError(f"{path}: unexpected header")
    for row in table.rows[1:]:
        record = dict(zip(KEYS, row, strict=True))
        record["sourceRow"] = int(record["sourceRow"])
        record["sourceFile"] = path.name
        record["derivativeModels"] = [
            model.strip() for model in record["derivativeModels"].splitlines() if model.strip()
        ]
        if not record["certificationNumber"] or not record["baseModel"]:
            raise ValueError(f"{path}: missing certification number or base model on row {record['sourceRow']}")
        yield record


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("exports", nargs="+", type=Path)
    args = parser.parse_args()
    records = [record for path in args.exports for record in read_export(path)]
    print(json.dumps(records, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
