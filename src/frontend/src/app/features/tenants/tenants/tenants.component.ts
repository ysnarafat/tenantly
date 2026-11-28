import { Component, OnInit, AfterViewInit, ViewChild } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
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
  selector: 'app-tenants',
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
  ],
  templateUrl: './tenants.component.html',
  styleUrls: ['./tenants.component.scss'],
})
export class TenantsComponent implements OnInit, AfterViewInit {
  displayedColumns: string[] = [
    'tenant',
    'type',
    'assignedUnit',
    'contact',
    'identification',
    'status',
    'joinedDate',
    'actions',
  ];

  dataSource = new MatTableDataSource<TenantRecord>([]);

  searchQuery: string = '';
  selectedType: string = 'All';
  selectedStatus: string = 'All';

  revealedNidIds = new Set<string>();
  revealedPhoneIds = new Set<string>();

  @ViewChild(MatPaginator) paginator!: MatPaginator;
  @ViewChild(MatSort) sort!: MatSort;

  readonly sampleTenants: TenantRecord[] = [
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

  ngOnInit(): void {
    this.dataSource.data = this.sampleTenants;
    this.setupCustomFilter();
  }

  ngAfterViewInit(): void {
    this.dataSource.paginator = this.paginator;
    this.dataSource.sort = this.sort;
  }

  get activeTenantsCount(): number {
    return this.sampleTenants.filter((t) => t.status === 'Active').length;
  }

  setupCustomFilter(): void {
    this.dataSource.filterPredicate = (data: TenantRecord) => {
      const query = this.searchQuery.trim().toLowerCase();
      const matchSearch =
        !query ||
        data.name.toLowerCase().includes(query) ||
        (data.companyName && data.companyName.toLowerCase().includes(query)) ||
        data.phone.toLowerCase().includes(query) ||
        data.email.toLowerCase().includes(query) ||
        data.nidOrRegNo.toLowerCase().includes(query) ||
        data.unit.toLowerCase().includes(query) ||
        data.property.toLowerCase().includes(query);

      const matchType = this.selectedType === 'All' || data.type === this.selectedType;
      const matchStatus = this.selectedStatus === 'All' || data.status === this.selectedStatus;

      return matchSearch && matchType && matchStatus;
    };
  }

  applyFilter(): void {
    this.dataSource.filter = `${this.searchQuery}_${this.selectedType}_${this.selectedStatus}`;
    if (this.dataSource.paginator) {
      this.dataSource.paginator.firstPage();
    }
  }

  clearFilters(): void {
    this.searchQuery = '';
    this.selectedType = 'All';
    this.selectedStatus = 'All';
    this.applyFilter();
  }

  togglePhoneMask(id: string): void {
    if (this.revealedPhoneIds.has(id)) {
      this.revealedPhoneIds.delete(id);
    } else {
      this.revealedPhoneIds.add(id);
    }
  }

  isPhoneRevealed(id: string): boolean {
    return this.revealedPhoneIds.has(id);
  }

  toggleNidMask(id: string): void {
    if (this.revealedNidIds.has(id)) {
      this.revealedNidIds.delete(id);
    } else {
      this.revealedNidIds.add(id);
    }
  }

  isNidRevealed(id: string): boolean {
    return this.revealedNidIds.has(id);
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

  openAddTenantDialog(): void {
    console.log('Open Add Tenant dialog');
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
}
