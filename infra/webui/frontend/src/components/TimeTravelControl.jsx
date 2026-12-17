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
          {option}
        </option>
      ))}
    </select>
  </label>
);

export default TimeTravelControl;
