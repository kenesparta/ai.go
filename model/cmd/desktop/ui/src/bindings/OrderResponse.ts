// Code generated from Go DTOs (internal/desktop). DO NOT EDIT.
import type { OrderLineResponse } from "./OrderLineResponse";

export interface OrderResponse {
  id: string;
  status: string;
  street: string;
  city: string;
  postal_code: string;
  total_cents: string;
  currency: string;
  lines: OrderLineResponse[];
  placed_at: string;
  shipped_at?: string | null;
}
