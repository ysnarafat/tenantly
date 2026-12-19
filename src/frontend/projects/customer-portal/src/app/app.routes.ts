import { inject } from '@angular/core';
import { Router, Routes } from '@angular/router';
import { AuthGuard } from './core/guards/auth.guard';
import { GuestGuard } from './core/guards/guest.guard';
import { superAdminGuard } from './core/guards/super-admin.guard';
import { orgAdminGuard } from './core/guards/org-admin.guard';
import { userManagementGuard } from './core/guards/user-management.guard';
import { permissionGuard } from './core/guards/permission.guard';
import { Permission } from './core/models/role.model';
import { provideState } from '@ngrx/store';
import { provideEffects } from '@ngrx/effects';
import { propertyReducer } from './features/properties/store/property.reducer';
import { buildingReducer } from './features/properties/store/building.reducer';
import { unitReducer } from './features/properties/store/unit.reducer';
import { PropertyEffects } from './features/properties/store/property.effects';
import { BuildingEffects } from './features/properties/store/building.effects';
import { UnitEffects } from './features/properties/store/unit.effects';

// `title` sets the document title via AppTitleStrategy (see core/seo). Kept as
// plain strings so the tab title is correct on first paint, independent of the
// app's async translations.
export const routes: Routes = [
  {
    path: '',
    redirectTo: ({ queryParams, fragment }) =>
      inject(Router).createUrlTree(['/home'], { queryParams, fragment: fragment ?? undefined }),
    pathMatch: 'full',
  },
  {
    path: 'home',
    loadComponent: () => import('./features/marketing/homepage/homepage').then((m) => m.Homepage),
    canActivate: [GuestGuard],
  },
  {
    path: 'contact',
    title: 'Contact',
    loadComponent: () => import('./features/marketing/contact/contact').then((m) => m.Contact),
  },
  {
    path: 'request-demo',
    title: 'Request a demo',
    loadComponent: () => import('./features/marketing/contact/contact').then((m) => m.Contact),
  },
  {
    path: 'login',
    title: 'Sign in',
    loadComponent: () => import('./features/auth/login/login').then((m) => m.Login),
    canActivate: [GuestGuard],
  },
  {
    path: 'forgot-password',
    title: 'Forgot password',
    loadComponent: () =>
      import('./features/auth/password-recovery/password-recovery').then((m) => m.PasswordRecovery),
    canActivate: [GuestGuard],
  },
  {
    path: 'reset-password',
    title: 'Reset password',
    data: { resetting: true },
    loadComponent: () =>
      import('./features/auth/password-recovery/password-recovery').then((m) => m.PasswordRecovery),
  },
  {
    path: 'accept-invitation',
    title: 'Activate your account',
    loadComponent: () =>
      import('./features/auth/invitation-activation/invitation-activation').then(
        (m) => m.InvitationActivation
      ),
  },
  {
    path: 'select-organization',
    title: 'Select organization',
    loadComponent: () =>
      import('./features/auth/organization-picker/organization-picker').then(
        (m) => m.OrganizationPicker
      ),
    canActivate: [AuthGuard],
  },
  {
    path: 'dashboard',
    title: 'Dashboard',
    loadComponent: () => import('./features/dashboard/dashboard').then((m) => m.Dashboard),
    canActivate: [AuthGuard],
  },
  {
    path: 'settings',
    title: 'Profile',
    loadComponent: () => import('./features/auth/profile/profile').then((m) => m.Profile),
    canActivate: [AuthGuard],
  },
  {
    path: 'support',
    title: 'Support Center',
    loadComponent: () =>
      import('./features/support/support-center/support-center').then((m) => m.SupportCenter),
    canActivate: [AuthGuard],
  },
  {
    path: 'properties',
    title: 'Properties',
    loadComponent: () =>
      import('./features/properties/property-list/property-list.component').then(
        (m) => m.PropertyListComponent
      ),
    canActivate: [AuthGuard, permissionGuard(Permission.MANAGE_PROPERTIES)],
    providers: [
      provideState('properties', propertyReducer),
      provideState('buildings', buildingReducer),
      provideState('units', unitReducer),
      provideEffects([PropertyEffects, BuildingEffects, UnitEffects]),
    ],
  },
  {
    path: 'properties/:id',
    title: 'Property Details',
    loadComponent: () =>
      import('./features/properties/property-detail/property-detail').then((m) => m.PropertyDetail),
    canActivate: [AuthGuard, permissionGuard(Permission.MANAGE_PROPERTIES)],
  },
  {
    path: 'properties/:propertyId/buildings/:buildingId',
    title: 'Building Details',
    loadComponent: () =>
      import('./features/properties/building-detail/building-detail').then((m) => m.BuildingDetail),
    canActivate: [AuthGuard, permissionGuard(Permission.MANAGE_PROPERTIES)],
  },
  {
    path: 'tenants',
    title: 'Tenants',
    loadComponent: () =>
      import('./features/tenants/tenants-responsive/tenants-responsive.component').then(
        (m) => m.TenantsComponent
      ),
    canActivate: [AuthGuard, permissionGuard(Permission.MANAGE_TENANTS)],
  },
  {
    path: 'tenants/new',
    title: 'New Tenant',
    loadComponent: () =>
      import('./features/tenants/add-tenant-page/add-tenant-page.component').then(
        (m) => m.AddTenantPageComponent
      ),
    canActivate: [AuthGuard, permissionGuard(Permission.MANAGE_TENANTS)],
  },
  {
    path: 'leases',
    title: 'Lease Management',
    loadComponent: () => import('./features/leases/lease-list/lease-list').then((m) => m.LeaseList),
    canActivate: [AuthGuard, permissionGuard(Permission.MANAGE_TENANTS)],
  },
  {
    path: 'leases/due',
    title: 'Rent Due',
    loadComponent: () => import('./features/leases/due-list/due-list').then((m) => m.DueList),
    canActivate: [AuthGuard, permissionGuard(Permission.VIEW_RENT_DUE)],
  },
  {
    path: 'payments',
    title: 'Payments',
    loadComponent: () =>
      import('./features/payments/payment-list/payment-list').then((m) => m.PaymentList),
    canActivate: [AuthGuard, permissionGuard(Permission.VIEW_PAYMENTS)],
  },
  {
    path: 'payments/collect',
    title: 'Collect Payments',
    loadComponent: () =>
      import('./features/payments/payment-collect/payment-collect').then((m) => m.PaymentCollect),
    canActivate: [
      AuthGuard,
      permissionGuard(Permission.VIEW_PAYMENTS),
      permissionGuard(Permission.RECORD_PAYMENTS),
    ],
  },
  {
    path: 'payments/electricity',
    title: 'Electricity Bills',
    loadComponent: () => import('./features/billing-runs/billing-runs').then((m) => m.BillingRuns),
    canActivate: [
      AuthGuard,
      permissionGuard(Permission.VIEW_PAYMENTS),
      permissionGuard(Permission.RECORD_PAYMENTS),
    ],
  },
  {
    path: 'reports',
    title: 'Reports & Analysis',
    loadComponent: () => import('./features/reports/report-analysis').then((m) => m.ReportAnalysis),
    canActivate: [AuthGuard, permissionGuard(Permission.VIEW_REPORTS)],
  },
  {
    path: 'documents',
    title: 'Documents',
    loadComponent: () =>
      import('./features/attachments/attachment-list/attachment-list').then(
        (m) => m.AttachmentList
      ),
    canActivate: [AuthGuard, permissionGuard(Permission.VIEW_DOCUMENTS)],
  },
  {
    path: 'users',
    title: 'User Management',
    loadComponent: () => import('./features/users/user-list/user-list').then((m) => m.UserList),
    canActivate: [AuthGuard, userManagementGuard],
  },
  {
    path: 'admin',
    canActivate: [AuthGuard, orgAdminGuard],
    children: [
      {
        path: 'organizations',
        title: 'Organizations',
        loadComponent: () =>
          import('./features/admin/organization-management/organization-list').then(
            (m) => m.OrganizationListComponent
          ),
        canActivate: [superAdminGuard],
      },
      {
        path: 'organizations/new',
        title: 'New organization',
        loadComponent: () =>
          import('./features/admin/organization-management/organization-create').then(
            (m) => m.OrganizationCreateComponent
          ),
        canActivate: [superAdminGuard],
      },
      {
        path: 'invitations',
        title: 'Invitations',
        loadComponent: () =>
          import('./features/admin/user-onboarding/pending-invitations').then(
            (m) => m.PendingInvitationsComponent
          ),
      },
      {
        path: 'invitations/new',
        title: 'Invite user',
        loadComponent: () =>
          import('./features/admin/user-onboarding/invite-user').then((m) => m.InviteUserComponent),
      },
      {
        path: 'users',
        title: 'User Management',
        loadComponent: () => import('./features/users/user-list/user-list').then((m) => m.UserList),
        canActivate: [userManagementGuard],
      },
      {
        path: 'users/new',
        title: 'New user',
        loadComponent: () =>
          import('./features/admin/user-management/create-user').then((m) => m.CreateUserComponent),
        canActivate: [userManagementGuard],
      },
    ],
  },
  // Legacy routes for backward compatibility
  {
    path: 'billing-runs',
    redirectTo: 'payments/electricity',
    pathMatch: 'full',
  },
  {
    path: 'shops',
    redirectTo: 'properties',
    pathMatch: 'full',
  },
  {
    path: 'attachments',
    redirectTo: 'documents',
    pathMatch: 'full',
  },
  // 403 — reached when a role guard blocks access
  {
    path: 'unauthorized',
    title: 'Access denied',
    loadComponent: () =>
      import('./features/errors/unauthorized/unauthorized').then((m) => m.Unauthorized),
    canActivate: [AuthGuard],
  },
  {
    path: '401',
    redirectTo: '/403',
    pathMatch: 'full',
  },
  {
    path: '403',
    title: 'Access denied',
    loadComponent: () =>
      import('./features/errors/unauthorized/unauthorized').then((m) => m.Unauthorized),
  },
  {
    path: '404',
    loadComponent: () => import('./features/errors/not-found/not-found').then((m) => m.NotFound),
  },
  {
    path: '**',
    redirectTo: '/404',
  },
];
