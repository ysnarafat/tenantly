import { Component, OnInit, OnDestroy, inject, signal, computed } from '@angular/core';
import { CommonModule } from '@angular/common';

import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatMenuModule } from '@angular/material/menu';
import { MatTooltipModule } from '@angular/material/tooltip';
import { MatDividerModule } from '@angular/material/divider';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatSnackBar, MatSnackBarModule } from '@angular/material/snack-bar';
import { Router } from '@angular/router';
import { Subject } from 'rxjs';
import { takeUntil } from 'rxjs/operators';
import { Store } from '@ngrx/store';
import { Actions, ofType } from '@ngrx/effects';
import { AppState } from '../../store';
import * as AuthSelectors from '../../store/auth/auth.selectors';
import * as AuthActions from '../../store/auth/auth.actions';
import { OrganizationService } from '../../core/services/organization.service';
import { UserOrganization } from '../../core/models/organization.model';
import { avatarColorFor, avatarInitials, orgBadge } from '../utils/avatar.utils';
import { notifyError } from '../utils/notify.utils';

const ROLE_LABELS: Record<string, string> = {
  SUPER_ADMIN: 'Super Admin',
  ORG_ADMIN: 'Org Admin',
  Admin: 'Admin',
  PropertyManager: 'Property Manager',
  Accountant: 'Accountant',
};

@Component({
  selector: 'app-organization-selector',
  standalone: true,
  imports: [
    CommonModule,
    MatButtonModule,
    MatIconModule,
    MatMenuModule,
    MatTooltipModule,
    MatDividerModule,
    MatProgressSpinnerModule,
    MatSnackBarModule,
  ],
  templateUrl: './organization-selector.html',
  styleUrls: ['./organization-selector.scss'],
})
export class OrganizationSelector implements OnInit, OnDestroy {
  private router = inject(Router);
  private orgService = inject(OrganizationService);
  private store = inject(Store<AppState>);
  private actions$ = inject(Actions);
  private snackBar = inject(MatSnackBar);
  private destroy$ = new Subject<void>();

  readonly avatarColorFor = avatarColorFor;
  readonly avatarInitials = avatarInitials;
  readonly orgBadge = orgBadge;

  userOrganizations = signal<UserOrganization[]>([]);
  currentOrganizationId = signal<number | null>(null);
  isSuperAdmin = signal(false);
  isLoading = signal(false);

  currentOrgName = computed(() => {
    const orgs = this.userOrganizations();
    const currentId = this.currentOrganizationId();
    if (!currentId || orgs.length === 0) return 'Organization';

    const currentOrg = orgs.find((org) => org.organization_id === currentId);
    return currentOrg?.organization.name || 'Organization';
  });

  ngOnInit() {
    this.store
      .select(AuthSelectors.selectUserOrganizations)
      .pipe(takeUntil(this.destroy$))
      .subscribe((orgs) => {
        this.userOrganizations.set(orgs || []);
      });

    this.store
      .select(AuthSelectors.selectCurrentOrganizationId)
      .pipe(takeUntil(this.destroy$))
      .subscribe((orgId) => {
        this.currentOrganizationId.set(orgId);
      });

    this.store
      .select(AuthSelectors.selectIsSuperAdmin)
      .pipe(takeUntil(this.destroy$))
      .subscribe((isSA) => this.isSuperAdmin.set(isSA));

    this.actions$
      .pipe(ofType(AuthActions.switchOrganizationSuccess), takeUntil(this.destroy$))
      .subscribe(() => this.isLoading.set(false));

    this.actions$
      .pipe(ofType(AuthActions.switchOrganizationFailure), takeUntil(this.destroy$))
      .subscribe(() => {
        this.isLoading.set(false);
        notifyError(this.snackBar, 'Could not switch organization. Please try again.', 4000);
      });

    this.orgService.restoreOrganizationContext();
  }

  selectOrganization(organization: UserOrganization) {
    if (this.isCurrentOrg(organization.organization_id)) {
      return;
    }

    this.isLoading.set(true);
    this.store.dispatch(
      AuthActions.switchOrganization({ organizationId: organization.organization_id })
    );
  }

  isCurrentOrg(orgId: number): boolean {
    return this.currentOrganizationId() === orgId;
  }

  formatRole(role: string): string {
    return ROLE_LABELS[role] || role;
  }

  manageOrganizations() {
    this.router.navigate(['/admin/organizations']);
  }

  ngOnDestroy() {
    this.destroy$.next();
    this.destroy$.complete();
  }
}
