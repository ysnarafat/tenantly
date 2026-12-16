import { TranslateModule } from '@ngx-translate/core';
import { AttachmentDialogComponent } from '../../../shared/components/document-attachments/attachment-dialog.component';
import {
  Component,
  OnInit,
  AfterViewInit,
  ViewChild,
  computed,
  inject,
  signal,
} from '@angular/core';
import { CommonModule } from '@angular/common';
import { BreakpointObserver } from '@angular/cdk/layout';
import { FormsModule } from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { toSignal } from '@angular/core/rxjs-interop';
import { MatTableDataSource, MatTableModule } from '@angular/material/table';
import { MatPaginator, MatPaginatorModule } from '@angular/material/paginator';
import { MatSort, MatSortModule } from '@angular/material/sort';
import { MatCardModule } from '@angular/material/card';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatSelectModule } from '@angular/material/select';
import { MatInputModule } from '@angular/material/input';
import { MatChipsModule } from '@angular/material/chips';
import { MatMenuModule } from '@angular/material/menu';
import { MatTooltipModule } from '@angular/material/tooltip';
import { MatExpansionModule } from '@angular/material/expansion';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatSnackBar } from '@angular/material/snack-bar';
import { MatDialog, MatDialogModule } from '@angular/material/dialog';
import { map } from 'rxjs/operators';
import { TenantService } from '../../../core/services/tenant.service';
import { Tenant } from '../../../core/models/tenant.model';
import { TenantFormDialogComponent } from '../tenant-form-dialog/tenant-form-dialog';
import { ConfirmDeleteDialogComponent } from '../../../shared/components/confirm-delete-dialog/confirm-delete-dialog';
import { CreateLeaseDialogComponent } from '../../leases/create-lease-dialog/create-lease-dialog';

import { notifyError } from '../../../shared/utils/notify.utils';

export interface TenantRecord {
  id: string;
  name: string;
  companyName?: string;
  avatarInitials: string;
  type: 'Individual' | 'Corporate';
  phone: string;
  email: string;
  nidOrRegNo: string;
  property: string;
  building: string;
  unit: string;
  status: 'Active' | 'Inactive' | 'Pending Verification';
  joinedDate: string;
  activeLeasesCount: number;
}

@Component({
  selector: 'app-tenants-responsive',
  standalone: true,
  imports: [
    CommonModule,
    TranslateModule,
    FormsModule,
    MatTableModule,
    MatPaginatorModule,
    MatSortModule,
    MatCardModule,
    MatButtonModule,
    MatIconModule,
    MatFormFieldModule,
    MatSelectModule,
    MatInputModule,
    MatChipsModule,
    MatMenuModule,
    MatTooltipModule,
    MatExpansionModule,
    MatProgressSpinnerModule,
    MatDialogModule,
    RouterModule,
  ],
  templateUrl: './tenants-responsive.component.html',
  styleUrls: ['./tenants-responsive.component.scss'],
})
export class TenantsComponent implements OnInit, AfterViewInit {
  openAttachments(id: string | number): void {
    this.dialog.open(AttachmentDialogComponent, {
      width: '760px',
      maxWidth: '95vw',
      data: { entityType: 'tenant', entityId: Number(id) },
    });
  }

  private breakpointObserver = inject(BreakpointObserver);
  private tenantService = inject(TenantService);
  private router = inject(Router);
  private dialog = inject(MatDialog);
  private snackBar = inject(MatSnackBar);

  // ── Single source of truth ────────────────────────────────────────────────
  tenants = signal<TenantRecord[]>([]);
  loading = signal(false);

  // ── Unified search & filter signals (mutate both desktop + mobile) ────────
  searchQuery = signal('');
  selectedType = signal('All');
  selectedStatus = signal('All');

  // ── Responsive breakpoint signal (desktop vs mobile presentation) ─────────
  isMobile = toSignal(
    this.breakpointObserver.observe('(max-width: 768px)').pipe(map((state) => state.matches)),
    { initialValue: false }
  );

  // ── Privacy masking state (shared across all viewports) ───────────────────
  revealedNidIds = signal<Set<string>>(new Set());
  revealedPhoneIds = signal<Set<string>>(new Set());

  // ── MatTableDataSource instance (desktop only, powers paginator/sort) ─────
  dataSource = new MatTableDataSource<TenantRecord>([]);

  @ViewChild(MatPaginator) paginator!: MatPaginator;
  @ViewChild(MatSort) sort!: MatSort;

  readonly desktopColumns: string[] = [
    'tenant',
    'type',
    'assignedUnit',
    'contact',
    'identification',
    'status',
    'joinedDate',
    'actions',
  ];

  // ── Derived state (powers BOTH desktop + mobile) ──────────────────────────
  filteredTenants = computed(() => {
    const query = this.searchQuery().trim().toLowerCase();
    const type = this.selectedType();
    const status = this.selectedStatus();

    return this.tenants().filter((tenant) => {
      const matchSearch =
        !query ||
        tenant.name.toLowerCase().includes(query) ||
        (tenant.companyName && tenant.companyName.toLowerCase().includes(query)) ||
        tenant.phone.toLowerCase().includes(query) ||
        tenant.email.toLowerCase().includes(query) ||
        tenant.nidOrRegNo.toLowerCase().includes(query) ||
        tenant.unit.toLowerCase().includes(query) ||
        tenant.property.toLowerCase().includes(query);

      const matchType = type === 'All' || tenant.type === type;
      const matchStatus = status === 'All' || tenant.status === status;

      return matchSearch && matchType && matchStatus;
    });
  });

  totalCount = computed(() => this.filteredTenants().length);
  activeCount = computed(() => this.filteredTenants().filter((t) => t.status === 'Active').length);

  ngOnInit(): void {
    this.loadTenants();
  }

  ngAfterViewInit(): void {
    this.dataSource.paginator = this.paginator;
    this.dataSource.sort = this.sort;
  }

  // ── Load tenants from backend ─────────────────────────────────────────────
  loadTenants(): void {
    this.loading.set(true);
    this.tenantService.getAllTenants(1, 200).subscribe({
      next: (response) => {
        const backendTenants = response.tenants || [];
        this.tenants.set(backendTenants.map(this.mapBackendToFrontend));
        this.applyFilter();
        this.loading.set(false);
      },
      error: (err) => {
        console.error('Error fetching tenants:', err);
        notifyError(this.snackBar, 'Failed to load tenants');
        this.loading.set(false);
      },
    });
  }

  // ── Map backend Tenant to frontend TenantRecord ───────────────────────────
  private mapBackendToFrontend = (t: Tenant): TenantRecord => {
    const type = t.tenant_type === 'Business' ? 'Corporate' : 'Individual';
    const nameParts = (t.name ?? '').trim().split(/\s+/).filter(Boolean);
    let avatarInitials = '?';
    if (nameParts.length === 1) {
      avatarInitials = nameParts[0].slice(0, 2).toUpperCase();
    } else if (nameParts.length >= 2) {
      avatarInitials = (nameParts[0][0] + nameParts[nameParts.length - 1][0]).toUpperCase();
    }

    // Backend only returns last 4 digits of NID; we store those and mask on display
    const nidDisplay = t.nid_last_four ? `••••••••${t.nid_last_four}` : '—';

    // Status mapping: active=true → 'Active', active=false → 'Inactive'
    // We don't have 'Pending Verification' from backend, so treat inactive as Inactive
    const status = t.active ? 'Active' : 'Inactive';

    return {
      id: String(t.id),
      name: t.name,
      avatarInitials,
      type,
      phone: t.phone_number ?? '—',
      email: t.email ?? '—',
      nidOrRegNo: nidDisplay,
      property: '—', // Not available in flat Tenant model
      building: '—', // Not available in flat Tenant model
      unit: '—', // Not available in flat Tenant model
      status,
      joinedDate: t.created_at ? new Date(t.created_at).toISOString().split('T')[0] : '—',
      activeLeasesCount: 0, // Not available in flat Tenant model (see TenantWithLeases)
    };
  };

  // ── Filter / search handlers ──────────────────────────────────────────────
  applyFilter(): void {
    const filtered = this.filteredTenants();
    this.dataSource.data = filtered;
    this.dataSource.paginator?.firstPage();
  }

  clearFilters(): void {
    this.searchQuery.set('');
    this.selectedType.set('All');
    this.selectedStatus.set('All');
    this.applyFilter();
  }

  // ── Privacy masking toggles (shared across desktop + mobile) ──────────────
  togglePhoneMask(id: string): void {
    const next = new Set(this.revealedPhoneIds());
    if (next.has(id)) {
      next.delete(id);
    } else {
      next.add(id);
    }
    this.revealedPhoneIds.set(next);
  }

  isPhoneRevealed(id: string): boolean {
    return this.revealedPhoneIds().has(id);
  }

  toggleNidMask(id: string): void {
    const next = new Set(this.revealedNidIds());
    if (next.has(id)) {
      next.delete(id);
    } else {
      next.add(id);
    }
    this.revealedNidIds.set(next);
  }

  isNidRevealed(id: string): boolean {
    return this.revealedNidIds().has(id);
  }

  maskValue(value: string, showUnmasked: boolean): string {
    if (showUnmasked || !value || value === '—') {
      return value;
    }
    if (value.length <= 4) {
      return '••••';
    }
    return value.substring(0, 4) + '••••' + value.substring(value.length - 2);
  }

  // ── Dialog & mutation handlers ────────────────────────────────────────────
  openAddTenantDialog(): void {
    this.router.navigate(['/tenants/new']);
  }

  exportCsv(): void {
    console.log('Export CSV for tenants');
  }

  viewProfile(tenant: TenantRecord): void {
    this.dialog.open(TenantFormDialogComponent, {
      width: '600px',
      data: { mode: 'view', tenant },
    });
  }

  createLeaseForTenant(tenant: TenantRecord): void {
    void tenant;
    this.dialog.open(CreateLeaseDialogComponent, {
      data: { existingLease: null },
    });
  }

  editTenant(tenant: TenantRecord): void {
    this.dialog.open(TenantFormDialogComponent, {
      width: '600px',
      data: { mode: 'edit', tenant },
    });
  }

  archiveTenant(tenant: TenantRecord): void {
    this.dialog.open(ConfirmDeleteDialogComponent, {
      width: '400px',
      data: {
        entityLabel: 'tenant',
        entityName: tenant.name,
      },
    });
  }
}
