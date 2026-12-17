const durationUnits = {
  d: 'Day',
  h: 'Hour',
  m: 'Minute',
  s: 'Second',
  ms: 'Millisecond',
  us: 'Microsecond',
  µs: 'Microsecond',
  μs: 'Microsecond',
  ns: 'Nanosecond',
};

export const formatOption = (option) => {
  const blocks = /^0*([1-9][0-9]*)(?:blocks?|b)$/.exec(option);
  if (blocks) {
    const [, count] = blocks;
    return `${count} ${count === '1' ? 'Block' : 'Blocks'}`;
  }

  const speed = /^([1-9][0-9]*)x$/.exec(option);
  if (speed) return `${speed[1]}× Speed`;

  const duration = option.replace(/^\+/, '');
  const parts = Array.from(duration.matchAll(/(\d+(?:\.\d*)?|\.\d+)(ms|[uµμ]s|ns|[dhms])/g));
  if (parts.map(([part]) => part).join('') !== duration) return option;

  return parts
    .map(([, amount, unit]) => {
      const count = amount.replace(/^0+(?=\d)/, '').replace(/^\./, '0.');
      return `${count} ${durationUnits[unit]}${Number(count) === 1 ? '' : 's'}`;
    })
    .join(' ');
};

const TimeTravelControl = ({ label, icon, options, value = '', disabled, onChange }) => (
  <label className='time_travel_control'>
    <span className='time_travel_label' aria-hidden='true'>
      {icon ?? label}
    </span>
    <select
      aria-label={label}
      value={value}
      disabled={disabled}
      onChange={(event) => onChange(event.target.value)}
    >
      {!value && <option value='' hidden />}
      {options.map((option) => (
        <option key={option} value={option}>
          {formatOption(option)}
        </option>
      ))}
    </select>
  </label>
);

export default TimeTravelControl;
