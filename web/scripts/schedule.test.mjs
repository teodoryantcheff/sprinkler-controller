import assert from 'node:assert/strict'
import test from 'node:test'
import { displayRuns, remainingSeconds, editStartRule, localDateKey, weekDates } from '../src/lib/schedule.ts'

test('existing rules preserve zero repeats and exact solar times', () => {
  const defaults = { kind: 'fixed', count: 1, offset_min: -30 }
  const repeat = { kind: 'repeat', first: '05:00', every_min: 60 }
  const solar = { kind: 'solar', event: 'sunrise' }
  assert.equal(editStartRule(defaults, repeat).count, 0)
  assert.equal(editStartRule(defaults, solar).offset_min, 0)
  assert.equal(editStartRule(defaults, { ...repeat, count: 2 }).count, 2)
  assert.equal(editStartRule(defaults, { ...solar, offset_min: 10 }).offset_min, 10)
})

test('seven controller calendar dates across both Sofia clock changes', () => {
  for (const [instant, tomorrow, last] of [
    ['2027-03-27T23:30:00+02:00', '2027-03-28', '2027-04-02'],
    ['2027-10-31T00:30:00+03:00', '2027-11-01', '2027-11-06'],
  ]) {
    const dates = weekDates(localDateKey(Date.parse(instant), 'Europe/Sofia'))
    assert.equal(new Set(dates).size, 7)
    assert.equal(dates[1], tomorrow)
    assert.equal(dates[6], last)
  }
})

test('waiting lanes stay visible without counting as open valves', () => {
  const waiting = { state: 'waiting', remaining: 120 }
  const first = { state: 'running', remaining: 60, est_end: '2027-04-02T06:01:00Z' }
  const second = { ...first, remaining: 50 }
  const queued = { state: 'queued' }
  assert.deepEqual(displayRuns({ running: [waiting, first, second], queue: [queued] }), {
    active: [first, second],
    queued: [waiting, queued],
  })
  const end = Date.parse(first.est_end)
  assert.equal(remainingSeconds(waiting, end), 120)
  assert.equal(remainingSeconds(first, end - 60900), 60)
  assert.equal(remainingSeconds(first, end - 11200), 12)
  assert.equal(remainingSeconds(first, end + 1000), 0)
})
