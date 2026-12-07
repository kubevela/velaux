// Durations and cron schedules, as `+ui:type=Duration` and `+ui:type=Cron`
// check them as typed and read them back in words.

const durationPattern = /^(?:0|(?:[0-9]+(?:\.[0-9]+)?(?:ns|us|µs|ms|s|m|h))+)$/;
const durationMessage = 'Enter a duration such as 30s, 5m or 1h30m.';

// checkDuration is what is wrong with a Go duration, such as 1h30m, if
// anything. Kubernetes and Flux take only these units, so 1d is refused.
export function checkDuration(value: unknown): string | undefined {
  if (value === undefined || value === null || value === '') {
    return undefined;
  }
  return durationPattern.test(String(value)) ? undefined : durationMessage;
}

const durationUnits: Record<string, string> = {
  h: 'hour',
  m: 'minute',
  s: 'second',
  ms: 'millisecond',
  us: 'microsecond',
  µs: 'microsecond',
  ns: 'nanosecond',
};

function count(n: string | number, unit: string): string {
  return `${n} ${unit}${Number(n) === 1 ? '' : 's'}`;
}

// describeDuration reads a duration in words: 1h30m is 1 hour 30 minutes.
export function describeDuration(value: string): string | undefined {
  if (!durationPattern.test(value)) {
    return undefined;
  }
  const parts: string[] = [];
  const re = /([0-9]+(?:\.[0-9]+)?)(ns|us|µs|ms|s|m|h)/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(value))) {
    if (Number(m[1]) !== 0) {
      parts.push(count(m[1], durationUnits[m[2]]));
    }
  }
  return parts.length ? parts.join(' ') : 'no time';
}

interface CronField {
  name: string;
  min: number;
  max: number;
  names?: string[];
  full?: string[];
  // any is true where `?` may stand for every value.
  any?: boolean;
}

const months = ['JAN', 'FEB', 'MAR', 'APR', 'MAY', 'JUN', 'JUL', 'AUG', 'SEP', 'OCT', 'NOV', 'DEC'];
const monthNames = [
  'January',
  'February',
  'March',
  'April',
  'May',
  'June',
  'July',
  'August',
  'September',
  'October',
  'November',
  'December',
];
const days = ['SUN', 'MON', 'TUE', 'WED', 'THU', 'FRI', 'SAT'];
const dayNames = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

const cronFields: CronField[] = [
  { name: 'Minute', min: 0, max: 59 },
  { name: 'Hour', min: 0, max: 23 },
  { name: 'Day of month', min: 1, max: 31, any: true },
  { name: 'Month', min: 1, max: 12, names: months, full: monthNames },
  { name: 'Day of week', min: 0, max: 7, names: days, full: dayNames, any: true },
];

const macros: Record<string, string> = {
  '@yearly': '0 0 1 1 *',
  '@annually': '0 0 1 1 *',
  '@monthly': '0 0 1 * *',
  '@weekly': '0 0 * * 0',
  '@daily': '0 0 * * *',
  '@midnight': '0 0 * * *',
  '@hourly': '0 * * * *',
};

// fieldValue is a cron value as a number: digits, or a name such as JAN, which
// counts from 1 for months and from 0 for days.
function fieldValue(text: string, f: CronField): number | undefined {
  if (/^[0-9]+$/.test(text)) {
    return Number(text);
  }
  const i = f.names?.indexOf(text.toUpperCase());
  if (i === undefined || i < 0) {
    return undefined;
  }
  return f.name === 'Month' ? i + 1 : i;
}

function checkField(text: string, f: CronField): string | undefined {
  for (const item of text.split(',')) {
    if (item === '?' && f.any) {
      continue;
    }
    const [base, step, more] = item.split('/');
    if (more !== undefined || (step !== undefined && !/^[0-9]+$/.test(step))) {
      return `${f.name} ${item} has a step that is not a number.`;
    }
    if (step !== undefined && Number(step) === 0) {
      return `${f.name} ${item} steps by zero.`;
    }
    if (base === '*') {
      continue;
    }
    const ends = base.split('-');
    if (ends.length > 2) {
      return `${f.name} ${item} is not a value or a range.`;
    }
    const values: number[] = [];
    for (const end of ends) {
      const v = fieldValue(end, f);
      if (v === undefined) {
        return f.names
          ? `${f.name} ${end} is not a number or a name such as ${f.names[f.name === 'Month' ? 0 : 1]}.`
          : `${f.name} ${end} is not a number.`;
      }
      if (v < f.min || v > f.max) {
        return `${f.name} ${end} is out of range: ${f.min} to ${f.max}.`;
      }
      values.push(v);
    }
    if (values.length === 2 && values[0] > values[1]) {
      return `${f.name} ${item} runs backwards.`;
    }
  }
  return undefined;
}

// checkCron is what is wrong with a cron schedule, if anything: five fields,
// or a macro such as @daily or @every 1h, as KEDA's cron scaler and
// Kubernetes CronJobs take.
export function checkCron(value: unknown): string | undefined {
  if (value === undefined || value === null || value === '') {
    return undefined;
  }
  const text = String(value).trim();
  if (text.startsWith('@every ')) {
    return checkDuration(text.substring('@every '.length).trim());
  }
  if (text.startsWith('@')) {
    return macros[text]
      ? undefined
      : `${text} is not a schedule; use @hourly, @daily, @weekly, @monthly, @yearly or @every <duration>.`;
  }
  const parts = text.split(/\s+/);
  if (parts.length !== 5) {
    return 'A schedule has five fields: minute, hour, day of month, month and day of week.';
  }
  for (let i = 0; i < 5; i++) {
    const err = checkField(parts[i], cronFields[i]);
    if (err) {
      return err;
    }
  }
  return undefined;
}

function ordinal(n: number): string {
  const tens = n % 100;
  if (tens >= 11 && tens <= 13) {
    return `${n}th`;
  }
  return n + (['th', 'st', 'nd', 'rd'][n % 10] || 'th');
}

function and(items: string[]): string {
  return items.length < 2 ? items.join('') : `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`;
}

function named(text: string, f: CronField): string {
  const v = fieldValue(text, f);
  if (v === undefined || !f.full) {
    return text;
  }
  return f.name === 'Month' ? f.full[v - 1] : f.full[v % 7];
}

// list reads a field's items in words: 1,15 is 1 and 15, MON-FRI is Monday
// through Friday.
function list(text: string, f: CronField, unit: string): string {
  return and(
    text.split(',').map((item) => {
      const [base, step] = item.split('/');
      const span =
        base === '*'
          ? ''
          : base.includes('-')
          ? base
              .split('-')
              .map((e) => named(e, f))
              .join(' through ')
          : named(base, f);
      if (step === undefined) {
        return span;
      }
      return `every ${ordinal(Number(step))} ${unit}` + (span ? ` from ${span}` : '');
    })
  );
}

const single = (text: string) => /^[0-9]+$/.test(text);
const pad = (text: string) => text.padStart(2, '0');
const many = (text: string) => text.includes(',') || text.includes('-');

// describeCron reads a schedule in plain English, such as "At 09:00, on
// Monday through Friday".
export function describeCron(value: string): string | undefined {
  const text = value.trim();
  if (checkCron(text)) {
    return undefined;
  }
  if (text.startsWith('@every ')) {
    return `Every ${describeDuration(text.substring('@every '.length).trim())}`;
  }
  const [min, hour, dom, month, dow] = (macros[text] || text).split(/\s+/);
  const [fMin, fHour, fDom, fMonth, fDow] = cronFields;

  let time: string;
  if (single(min) && single(hour)) {
    time = `At ${pad(hour)}:${pad(min)}`;
  } else {
    const step = /^\*\/([0-9]+)$/.exec(min);
    const every = min === '*' || !!step;
    time =
      min === '*'
        ? 'Every minute'
        : step
        ? `Every ${step[1]} minutes`
        : `At minute${many(min) ? 's' : ''} ${list(min, fMin, 'minute')}`;
    const hourStep = /^\*\/([0-9]+)$/.exec(hour);
    if (hour === '*') {
      time += every ? '' : ' of every hour';
    } else if (hourStep) {
      time += ` of every ${ordinal(Number(hourStep[1]))} hour`;
    } else {
      time += ` of hour${many(hour) ? 's' : ''} ${list(hour, fHour, 'hour')}`;
    }
  }

  const anyDom = dom === '*' || dom === '?';
  const anyDow = dow === '*' || dow === '?';
  const onDom = `on day${many(dom) ? 's' : ''} ${list(dom, fDom, 'day')} of the month`;
  const onDow = `on ${list(dow, fDow, 'day')}`;
  const day = anyDom && anyDow ? 'every day' : anyDow ? onDom : anyDom ? onDow : `${onDom} or ${onDow}`;
  const inMonth = month === '*' ? '' : `, in ${list(month, fMonth, 'month')}`;
  return `${time}, ${day}${inMonth}`;
}
