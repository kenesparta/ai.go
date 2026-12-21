// Code generated from Go DTOs (internal/desktop). DO NOT EDIT.
export interface FieldError {
  field: string;
  reason: string;
}

export type CommandError = {
  kind: "invalid" | "forbidden" | "not_found" | "conflict" | "internal";
  code: string;
  fields?: FieldError[];
};
