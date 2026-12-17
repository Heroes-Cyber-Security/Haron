const TimeMachineControl = ({ label, icon, options, value = '', disabled, onChange }) => (
  <label className='time_machine_control'>
    <span className='time_machine_label' aria-hidden='true'>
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

export default TimeMachineControl;
