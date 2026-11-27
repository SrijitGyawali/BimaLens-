import test from 'node:test'
import assert from 'node:assert/strict'
import { npr, metricSort, metricValue, periodLabel } from '../src/format.ts'

test('NPR formatting preserves integers beyond JavaScript safe range', () => {
  assert.equal(npr('9007199254740993'), 'NPR 9,00,71,99,25,47,40,993')
})
test('monetary ranking uses exact integers', () => {
  const metric = value => ({ value, status: 'available', unit: 'NPR', source_ids: [] })
  assert.equal(metricSort(metric('9007199254740993'), metric('9007199254740992'), true), -1)
})
test('missing values are unavailable rather than zero', () => {
  assert.equal(metricValue({value:null,status:'unavailable',unit:'NPR',source_ids:[]}, 'npr'), 'Unavailable')
})
test('share movement displays percentage points', () => {
  assert.equal(metricValue({value:5,status:'available',unit:'pp',source_ids:[]}, 'pp'), '+5 pp')
})
test('period label retains fiscal BS calendar', () => {
  assert.equal(periodLabel({month_bs:1,fiscal_year_bs:'2083/84',original_label:'Shrawan 2083'}), 'Shrawan · FY 2083/84 BS')
})
