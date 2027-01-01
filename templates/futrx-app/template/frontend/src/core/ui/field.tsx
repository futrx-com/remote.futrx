import { type ReactNode, useId, useLayoutEffect, useRef } from "react";

interface FieldProps {
  label: string;
  value: string;
  onChange: (value: string) => void;
  hint?: ReactNode;
  type?: "text" | "email" | "number" | "date" | "time" | "tel" | "url" | "search";
  rows?: number; // More than one line. It grows with the text.
  placeholder?: string;
  maxLength?: number;
  required?: boolean;
  focus?: boolean;
}

export function Field({ label, value, onChange, hint, type = "text", rows, placeholder, maxLength, required, focus }: FieldProps) {
  const id = useId();
  const area = useRef<HTMLTextAreaElement>(null);
  useLayoutEffect(() => {
    if (area.current) {
      area.current.style.height = "auto";
      area.current.style.height = `${area.current.scrollHeight + 2}px`;
    }
  }, [value]);
  const shared = { id, value, placeholder, maxLength, required, "aria-describedby": hint ? `${id}-hint` : undefined };
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {rows ? (
        <textarea {...shared} ref={area} rows={rows} onChange={(event) => onChange(event.currentTarget.value)} />
      ) : (
        <input {...shared} type={type} inputMode={type === "number" ? "decimal" : undefined} autoFocus={focus} onChange={(event) => onChange(event.currentTarget.value)} />
      )}
      {hint ? (
        <p className="hint" id={`${id}-hint`}>
          {hint}
        </p>
      ) : null}
    </div>
  );
}

export function Switch({ label, text, on, onChange, disabled }: { label: string; text?: ReactNode; on: boolean; onChange: (on: boolean) => void; disabled?: boolean }) {
  return (
    <label className="row switch">
      <span className="row-text">
        <strong>{label}</strong>
        {text ? <span>{text}</span> : null}
      </span>
      <input type="checkbox" role="switch" checked={on} disabled={disabled} onChange={(event) => onChange(event.currentTarget.checked)} />
    </label>
  );
}

// One choice out of a few, such as day, week and month.
export function Segmented<T extends string>({ label, options, value, onChange }: { label: string; options: { value: T; label: string }[]; value: T; onChange: (value: T) => void }) {
  const name = useId();
  return (
    <fieldset className="segmented">
      <legend>{label}</legend>
      {options.map((option) => (
        <label key={option.value}>
          <input type="radio" name={name} checked={option.value === value} onChange={() => onChange(option.value)} />
          <span>{option.label}</span>
        </label>
      ))}
    </fieldset>
  );
}
