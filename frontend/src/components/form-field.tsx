import { useId, type ReactNode } from "react"

type ControlProps = { id: string; "aria-describedby": string | undefined; "aria-invalid": boolean }

// Connects a control to its label, hint and error. The children receive the attributes for the control.
export function FormField({ label, hint, error, children }: {
  label: string
  hint?: ReactNode
  error?: string
  children: (control: ControlProps) => ReactNode
}) {
  const id = useId()
  const describedBy = [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(" ")
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="block text-sm font-medium">{label}</label>
      {children({ id, "aria-describedby": describedBy || undefined, "aria-invalid": error !== undefined })}
      {hint && <p id={`${id}-hint`} className="text-sm text-muted-foreground">{hint}</p>}
      {error && <p id={`${id}-error`} className="text-sm text-destructive">{error}</p>}
    </div>
  )
}
