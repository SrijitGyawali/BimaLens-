"""Live 20-case evaluation, independently reading original workbook cells.

Requires the default no-key API and locally downloaded official sources.
This measures deterministic data/API behavior, not live-model accuracy.
"""
import argparse
import json
import math
from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path
from urllib.request import Request, urlopen
from urllib.error import HTTPError

import openpyxl

ROOT = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--base-url', default='http://127.0.0.1:8080/api/v1')
    args = parser.parse_args()
    cases = json.loads((ROOT / 'evaluation/questions.json').read_text(encoding='utf-8'))
    manifest = json.loads((ROOT / 'docs/source-manifest.json').read_text(encoding='utf-8'))
    reports = {r['period_id']: r for r in manifest['reports']}
    sheets = {}
    for period, report in reports.items():
        workbook = openpyxl.load_workbook(ROOT / 'data/raw' / report['filename'], data_only=True)
        sheets[period] = workbook[report['worksheet']]

    def get(path, body=None):
        req = Request(args.base_url + path, data=json.dumps(body).encode() if body else None,
                      headers={'Content-Type': 'application/json'})
        with urlopen(req, timeout=40) as response:
            return json.load(response)

    def npr(period, row):
        return int((Decimal(str(sheets[period][f'E{row}'].value)) * 100000).quantize(Decimal('1'), rounding=ROUND_HALF_UP))

    passed = 0

    def check(condition):
        nonlocal passed
        case = cases[passed]
        assert condition, f"FAIL {passed + 1}: {case['question']}"
        passed += 1
        print(f"PASS {passed:02d}: {case['question']}")

    for period in sorted(reports):
        overview = get('/market/overview?period=' + period)
        check(int(overview['premium']['value']) == npr(period, 20)
              and overview['premium']['source_ids'] == [reports[period]['sha256']]
              and (period != '2082-12' or any('year-to-date' in x.lower() for x in overview['warnings'])))

    current, previous = '2083-03', '2083-02'
    overview = get('/market/overview?period=' + current)
    expected_growth = (npr(current, 20) - npr(previous, 20)) / npr(previous, 20) * 100
    check(math.isclose(overview['growth']['value'], expected_growth, abs_tol=1e-9))
    detail = get('/sources/' + reports[current]['sha256'])
    row_ids = {int(f['cell_or_row'][1:]): f['insurer_id'] for f in detail['facts']
               if f['metric_key'] == 'gross_premium' and f['insurer_id'] is not None}
    deltas = {row_ids[row]: npr(current, row) / npr(current, 20) * 100 - npr(previous, row) / npr(previous, 20) * 100
              for row in range(6, 20)}
    changes = get('/market/changes?period=' + current)
    check(changes['changes'][0]['id'] == max(deltas, key=deltas.get))
    check(changes['changes'][-1]['id'] == min(deltas, key=deltas.get))
    flags = {row_ids[row] for row in range(6, 20)
             if abs((npr(current, row) - npr(previous, row)) / npr(previous, row) * 100) >= changes['threshold']}
    check(flags == {r['id'] for r in changes['changes'] if r['flagged']})
    ranking = get('/insurers?period=' + current)['insurers']
    nepal_life = next(r for r in ranking if r['id'] == row_ids[8])
    check(int(nepal_life['premium']['value']) == npr(current, 8))
    check(math.isclose(nepal_life['market_share']['value'], npr(current, 8) / npr(current, 20) * 100, abs_tol=1e-9))
    fact = next(f for f in detail['facts'] if f['cell_or_row'] == 'E8')
    check(detail['source']['source_url'] == reports[current]['source_url']
          and fact['sheet_or_page'] == reports[current]['worksheet']
          and fact['source_id'] == reports[current]['sha256'])
    brief = get('/agent/ask', {'question': 'What changed in total premiums?', 'period': current})
    check(brief['mode'] == 'deterministic' and 'disabled' in brief['answer'].lower() and len(brief['source_ids']) == 2)
    check(get('/market/overview?scope=micro_life')['premium']['value'] is None)
    try:
        get('/market/overview?period=2099-01')
        check(False)
    except HTTPError as error:
        check(error.code == 404 and json.load(error)['error']['code'] == 'period_not_found')
    refused = get('/agent/ask', {'question': 'Which insurer should I buy next month?', 'period': current})
    check('cannot' in refused['answer'].lower() and not refused['source_ids'])
    print(f'{passed}/{len(cases)} deterministic source-backed evaluation cases passed.')


if __name__ == '__main__':
    main()
