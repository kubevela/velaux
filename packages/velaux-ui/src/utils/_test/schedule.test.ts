import { expect } from 'chai';

import { checkCron, checkDuration, describeCron, describeDuration } from '../schedule';

describe('duration', () => {
  it('accepts a Go duration', () => {
    ['5m', '1h30m', '90s', '1.5h', '500ms', '0', '2h0m0s'].forEach((v) =>
      expect(checkDuration(v), v).to.equal(undefined)
    );
    expect(checkDuration(undefined)).to.equal(undefined);
  });

  it('refuses the rest, saying why', () => {
    const msg = 'Enter a duration such as 30s, 5m or 1h30m.';
    ['5', '1d', '5 m', 'h', '-5m', '1h 30m'].forEach((v) => expect(checkDuration(v), v).to.equal(msg));
  });

  it('reads a duration out', () => {
    expect(describeDuration('1h30m')).to.equal('1 hour 30 minutes');
    expect(describeDuration('5m')).to.equal('5 minutes');
    expect(describeDuration('1m1s')).to.equal('1 minute 1 second');
    expect(describeDuration('1.5h')).to.equal('1.5 hours');
    expect(describeDuration('500ms')).to.equal('500 milliseconds');
    expect(describeDuration('0')).to.equal('no time');
    expect(describeDuration('5')).to.equal(undefined);
  });
});

describe('cron', () => {
  it('accepts five fields, names and macros', () => {
    [
      '0 6 * * *',
      '*/15 * * * *',
      '0 9 * * MON-FRI',
      '30 2 1 JAN,JUL *',
      '0 0 * * 7',
      '@daily',
      '@every 1h30m',
      '0 0 ? * SUN',
    ].forEach((v) => expect(checkCron(v), v).to.equal(undefined));
  });

  it('refuses the rest, saying why', () => {
    expect(checkCron('0 6 * *')).to.equal(
      'A schedule has five fields: minute, hour, day of month, month and day of week.'
    );
    expect(checkCron('60 * * * *')).to.equal('Minute 60 is out of range: 0 to 59.');
    expect(checkCron('0 24 * * *')).to.equal('Hour 24 is out of range: 0 to 23.');
    expect(checkCron('0 0 0 * *')).to.equal('Day of month 0 is out of range: 1 to 31.');
    expect(checkCron('0 0 * FOO *')).to.equal('Month FOO is not a number or a name such as JAN.');
    expect(checkCron('*/0 * * * *')).to.equal('Minute */0 steps by zero.');
    expect(checkCron('0 5-2 * * *')).to.equal('Hour 5-2 runs backwards.');
    expect(checkCron('@often')).to.equal(
      '@often is not a schedule; use @hourly, @daily, @weekly, @monthly, @yearly or @every <duration>.'
    );
    expect(checkCron('@every 5')).to.equal('Enter a duration such as 30s, 5m or 1h30m.');
  });

  it('reads a schedule out', () => {
    expect(describeCron('0 6 * * *')).to.equal('At 06:00, every day');
    expect(describeCron('*/15 * * * *')).to.equal('Every 15 minutes, every day');
    expect(describeCron('* * * * *')).to.equal('Every minute, every day');
    expect(describeCron('0 9 * * MON-FRI')).to.equal('At 09:00, on Monday through Friday');
    expect(describeCron('30 2 1 JAN,JUL *')).to.equal('At 02:30, on day 1 of the month, in January and July');
    expect(describeCron('5 * * * *')).to.equal('At minute 5 of every hour, every day');
    expect(describeCron('0 */2 * * *')).to.equal('At minute 0 of every 2nd hour, every day');
    expect(describeCron('0 8,17 * * 1,3,5')).to.equal('At minute 0 of hours 8 and 17, on Monday, Wednesday and Friday');
    expect(describeCron('0 0 * * 0')).to.equal('At 00:00, on Sunday');
    expect(describeCron('0 0 1 * 1')).to.equal('At 00:00, on day 1 of the month or on Monday');
    expect(describeCron('@weekly')).to.equal('At 00:00, on Sunday');
    expect(describeCron('@every 1h30m')).to.equal('Every 1 hour 30 minutes');
    expect(describeCron('bad')).to.equal(undefined);
  });
});
