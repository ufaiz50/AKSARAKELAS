import type { EntityId } from "@/types/api";
import type { Jenjang } from "@/lib/jenjang";

export type SubscriptionStatus = "trial" | "active" | "grace" | "expired";

export type School = {
  id?: EntityId;
  uuid?: EntityId;
  name: string;
  code?: string;
  address?: string;
  npsn?: string;
  nsm?: string;
  unit_type?: string;
  jenjang?: Jenjang | null;
  supported_grade_levels?: number[];
  supported_fases?: string[];
  phone?: string;
  province?: string;
  postal_code?: string;
  foundation?: string;
  report_place?: string;
  report_date?: string;
  principal_name?: string;
  principal_nip?: string;
  principal_user_id?: string | null;
  logo?: string;
  report_watermark_enabled?: boolean;
  cover_html?: string;
  cover_docx_name?: string;
  subscription_status?: SubscriptionStatus;
  subscription_expires_at?: string;
  subscription_grace_until?: string | null;
  subscription_plan?: string;
  subscription_plan_id?: EntityId | null;
};
