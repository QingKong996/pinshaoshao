import { useState, type FormEvent } from "react"
import { Search } from "lucide-react"
import { useNavigate } from "react-router"
import { Button } from "@/shared/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/shared/ui/card"
import { Field, FieldError, FieldLabel } from "@/shared/ui/field"
import { Input } from "@/shared/ui/input"

export function MockLookupCard({
  inputId,
  title,
  description,
  label,
  placeholder,
  requiredMessage,
  submitLabel,
  buildDetailPath,
}: {
  inputId: string
  title: string
  description: string
  label: string
  placeholder: string
  requiredMessage: string
  submitLabel: string
  buildDetailPath: (value: string) => string
}) {
  const navigate = useNavigate()
  const [value, setValue] = useState("")
  const [error, setError] = useState(false)

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const trimmed = value.trim()
    if (!trimmed) {
      setError(true)
      return
    }
    navigate(buildDetailPath(trimmed))
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
        <CardDescription>{description}</CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={onSubmit} className="space-y-4">
          <Field data-invalid={error ? true : undefined}>
            <FieldLabel htmlFor={inputId}>{label}</FieldLabel>
            <Input
              id={inputId}
              autoComplete="off"
              className="font-mono"
              placeholder={placeholder}
              value={value}
              aria-invalid={error ? true : undefined}
              onChange={(event) => {
                setValue(event.target.value)
                setError(false)
              }}
            />
            {error ? <FieldError>{requiredMessage}</FieldError> : null}
          </Field>
          <Button type="submit" variant="outline" className="w-full">
            <Search aria-hidden />
            {submitLabel}
          </Button>
        </form>
      </CardContent>
    </Card>
  )
}
