export interface LoginResponse {
  token: string;
  user: { role: string; email: string };
}

export interface Plan {
  id: number;
  code: string;
  name_en: string;
  name_bn: string;
  description_en: string;
  description_bn: string;
  price_minor: number | null;
  currency: string;
  billing_period: 'monthly' | 'yearly';
  max_users: number;
  max_properties: number | null;
  features_en: string[];
  features_bn: string[];
  is_public: boolean;
  is_active: boolean;
  sort_order: number;
}

export interface PlanDraft extends Plan {
  price_taka: number | null;
  features_en_text: string;
  features_bn_text: string;
  saving?: boolean;
}

export interface CustomerOrganization {
  id: number;
  name: string;
  slug: string;
  subscription_tier: string;
  max_users: number;
  active: boolean;
  contact_name: string;
  contact_email: string;
  subscription_status: string;
  subscription_plan_code: string;
  subscription_renews_at: string | null;
  edit_plan_code: string;
  edit_status: string;
  edit_renews_at: string;
  saving?: boolean;
}

export interface OrganizationInvitation {
  id: number;
  organization_id: number;
  organization_name: string;
  email: string;
  role: string;
  expires_at: string;
  email_delivery_status: 'unknown' | 'pending' | 'sent' | 'failed';
  last_sent_at: string | null;
}

export interface OrganizationOnboardingResponse {
  organization: { id: number; name: string };
  invitation: OrganizationInvitation;
}

export interface SupportCase {
  id: number;
  organization_id: number;
  organization: string;
  subject: string;
  description: string;
  status: string;
  priority: string;
  assigned_to: number | null;
  created_at: string;
  updated_at: string;
}

export interface SupportAgent {
  id: number;
  name: string;
}

export interface SupportMessage {
  id: number;
  case_id: number;
  author: string;
  body: string;
  created_at: string;
}

export interface SupportNote {
  id: number;
  author: string;
  body: string;
  created_at: string;
}

export type PortalTab = 'plans' | 'customers' | 'onboarding' | 'support';
