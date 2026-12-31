import type { FormEvent } from "react";

import { Field } from "#core/ui/field.tsx";
import type { Draft } from "#modules/zz-items/transport/zz-items.ts";

interface FormProps {
  id: string; // The button that saves is outside the form and uses this.
  value: Draft;
  onChange: (value: Draft) => void;
  onSave: () => void;
  focus?: boolean;
}

export function ZzItemForm({ id, value, onChange, onSave, focus }: FormProps) {
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onSave();
  }
  return (
    <form className="form" id={id} onSubmit={submit}>
      <Field label="Title" value={value.title} onChange={(title) => onChange({ ...value, title })} maxLength={200} required focus={focus} />
      <Field label="Details" value={value.details} onChange={(details) => onChange({ ...value, details })} rows={4} maxLength={10_000} />
    </form>
  );
}
