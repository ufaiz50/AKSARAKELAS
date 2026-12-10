import type { EntityId } from "@/types/api";
import type { SubscriptionStatus } from "@/types/school";

export type { SubscriptionStatus };

export type SubscriptionPlan = {
  id: EntityId;
  code: string;
  name: string;
  duration_years: number;
  price_idr: number;
  is_active: boolean;
  description: string;
  created_at?: string;
  updated_at?: string;
};

export type CreateSubscriptionPlanPayload = {
  code: string;
  name: string;
  duration_years: number;
  price_idr: number;
  is_active: boolean;
  description: string;
};

export type UpdateSubscriptionPlanPayload = Partial<CreateSubscriptionPlanPayload>;

export type SubscriptionInvoiceStatus = "unpaid" | "paid" | "void";

export type SubscriptionInvoice = {
  id: EntityId;
  invoice_number: string;
  school_id: EntityId;
  plan_id?: EntityId | null;
  plan_name_snapshot: string;
  price_idr_snapshot: number;
  years_snapshot: number;
  amount_idr: number;
  status: SubscriptionInvoiceStatus;
  period_start: string;
  period_end: string;
  payment_method?: string;
  notes?: string;
  void_reason?: string;
  issued_at: string;
  paid_at?: string | null;
  paid_by?: string;
  created_by?: string;
  school_name?: string;
  formatted_amount?: string;
  terbilang?: string;
};

export type SubscriptionInvoiceListResponse = {
  data: SubscriptionInvoice[];
  meta?: {
    count?: number;
    total?: number;
    offset?: number;
    limit?: number;
  };
};

export type RenewSchoolRequest = {
  plan_id?: EntityId;
  years?: number;
  plan?: string;
  amount?: number;
  payment_method?: string;
  notes?: string;
  reason?: string;
  mark_paid?: boolean;
};

export type RenewInvoiceSnapshot = {
  id?: EntityId;
  invoice_number?: string;
  invoice_no?: string;
  issued_at?: string;
  school_id?: EntityId;
  school_name?: string;
  npsn?: string;
  plan_id?: EntityId | null;
  plan?: string;
  plan_name_snapshot?: string;
  price_idr_snapshot?: number;
  years?: number;
  years_snapshot?: number;
  amount?: number;
  amount_idr?: number;
  formatted_amount?: string;
  terbilang?: string;
  status?: SubscriptionInvoiceStatus;
  period_start?: string;
  period_end?: string;
  valid_until?: string;
  payment_method?: string;
  notes?: string;
  paid_at?: string | null;
  paid_by?: string;
  created_by?: string;
};

export type MarkInvoicePaidPayload = {
  payment_method?: string;
  notes?: string;
  paid_at?: string;
};

export type VoidInvoicePayload = {
  reason: string;
};
