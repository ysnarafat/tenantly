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
import { map } from 'rxjs/operators';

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
  ],
  templateUrl: './tenants-responsive.component.html',
  styleUrls: ['./tenants-responsive.component.scss'],
})
export class TenantsComponent implements OnInit, AfterViewInit {
  private breakpointObserver = inject(BreakpointObserver);

  // ── Single source of truth ────────────────────────────────────────────────
  tenants = signal<TenantRecord[]>([]);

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
    this.tenants.set(this.createSampleTenants());
    this.applyFilter();
  }

  ngAfterViewInit(): void {
    this.dataSource.paginator = this.paginator;
    this.dataSource.sort = this.sort;
  }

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
    next.has(id) ? next.delete(id) : next.add(id);
    this.revealedPhoneIds.set(next);
  }

  isPhoneRevealed(id: string): boolean {
    return this.revealedPhoneIds().has(id);
  }

  toggleNidMask(id: string): void {
    const next = new Set(this.revealedNidIds());
    next.has(id) ? next.delete(id) : next.add(id);
    this.revealedNidIds.set(next);
  }

  isNidRevealed(id: string): boolean {
    return this.revealedNidIds().has(id);
  }

  maskValue(value: string, showUnmasked: boolean): string {
    if (showUnmasked || !value) {
      return value;
    }
    if (value.length <= 4) {
      return '••••';
    }
    return value.substring(0, 4) + '••••' + value.substring(value.length - 2);
  }

  // ── Dialog & mutation handlers (prepend to master signal) ─────────────────
  openAddTenantDialog(): void {
    const newTenant: TenantRecord = {
      id: `TNT-${String(this.tenants().length + 1).padStart(3, '0')}`,
      name: 'New Tenant',
      avatarInitials: 'NT',
      type: 'Individual',
      phone: '',
      email: '',
      nidOrRegNo: '',
      property: '',
      building: '',
      unit: '',
      status: 'Pending Verification',
      joinedDate: new Date().toISOString().split('T')[0],
      activeLeasesCount: 0,
    };
    this.tenants.update((list) => [newTenant, ...list]);
    this.applyFilter();
  }

  exportCsv(): void {
    console.log('Export CSV for tenants');
  }

  viewProfile(tenant: TenantRecord): void {
    console.log('Navigate to tenant profile:', tenant);
  }

  createLeaseForTenant(tenant: TenantRecord): void {
    console.log('Create new lease agreement for:', tenant);
  }

  editTenant(tenant: TenantRecord): void {
    console.log('Open edit dialog for tenant:', tenant);
  }

  archiveTenant(tenant: TenantRecord): void {
    console.log('Archive tenant record:', tenant);
  }

  private createSampleTenants(): TenantRecord[] {
    return [
      {
        id: 'TNT-001',
        name: 'Rahman & Associates',
        companyName: 'Legal Advisory Services Ltd',
        avatarInitials: 'RA',
        type: 'Corporate',
        phone: '+880 1711-234567',
        email: 'contact@rahmanlegal.bd',
        nidOrRegNo: 'TRAD/DNCC/024859/2022',
        property: 'Gulshan Heights',
        building: 'Main Building',
        unit: 'Unit 4B',
        status: 'Active',
        joinedDate: '2026-01-01',
        activeLeasesCount: 1,
      },
      {
        id: 'TNT-002',
        name: 'Yeasin Arafat',
        avatarInitials: 'YA',
        type: 'Individual',
        phone: '+880 1819-876543',
        email: 'yeasin.arafat@gmail.com',
        nidOrRegNo: '19922692019000142',
        property: 'Gulshan Heights',
        building: 'Main Building',
        unit: 'Unit 101',
        status: 'Active',
        joinedDate: '2026-04-18',
        activeLeasesCount: 1,
      },
      {
        id: 'TNT-003',
        name: 'Bengal Cyber Systems Ltd',
        companyName: 'Software & IT Infrastructure',
        avatarInitials: 'BC',
        type: 'Corporate',
        phone: '+880 1610-998877',
        email: 'operations@bengalcyber.com',
        nidOrRegNo: 'TRAD/DSCC/019284/2021',
        property: 'Karwan Bazar Hub',
        building: 'Tower B',
        unit: 'Suite 10B',
        status: 'Active',
        joinedDate: '2026-03-01',
        activeLeasesCount: 1,
      },
      {
        id: 'TNT-004',
        name: 'Kamal Uddin',
        avatarInitials: 'KU',
        type: 'Individual',
        phone: '+880 1914-112233',
        email: 'kamal.uddin@outlook.com',
        nidOrRegNo: '19872610450000889',
        property: 'Default Property',
        building: 'Main Building',
        unit: 'Unit 225',
        status: 'Active',
        joinedDate: '2025-11-15',
        activeLeasesCount: 1,
      },
      {
        id: 'TNT-005',
        name: 'Farhan Kabir',
        avatarInitials: 'FK',
        type: 'Individual',
        phone: '+880 1552-334455',
        email: 'farhan.kabir@yahoo.com',
        nidOrRegNo: '19952690120000411',
        property: 'Meghna Tower',
        building: 'Main Tower',
        unit: 'Apt 402',
        status: 'Pending Verification',
        joinedDate: '2026-06-25',
        activeLeasesCount: 0,
      },
      {
        id: 'TNT-006',
        name: 'Tasnim Rahman',
        avatarInitials: 'TR',
        type: 'Individual',
        phone: '+880 1712-445566',
        email: 'tasnim.r@gmail.com',
        nidOrRegNo: '19902693450000912',
        property: 'Meghna Tower',
        building: 'Main Tower',
        unit: 'Unit 122',
        status: 'Inactive',
        joinedDate: '2025-08-01',
        activeLeasesCount: 0,
      },
    ];
  }
}
