import { Component, DestroyRef, inject, signal, computed, OnInit, Input } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { CommonModule } from '@angular/common';
import { MatTableModule, MatTableDataSource } from '@angular/material/table';
import { MatSortModule } from '@angular/material/sort';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatCardModule } from '@angular/material/card';
import { MatChipsModule } from '@angular/material/chips';
import { MatTooltipModule } from '@angular/material/tooltip';
import { TranslateModule } from '@ngx-translate/core';
import { finalize, forkJoin } from 'rxjs';
import { DataTable } from '../../../shared/components/data-table/data-table';
import { LeaseService, LeaseDue, DueSummary } from '../../../core/services/lease.service';
import { safeErrorMessage } from '../../../shared/utils/error.utils';
import { LoadingSpinner } from '../../../shared/components/loading-spinner/loading-spinner';

@Component({
  selector: 'app-due-list',
  standalone: true,
  imports: [
    CommonModule,
    MatTableModule,
    MatSortModule,
    MatButtonModule,
    MatIconModule,
    MatCardModule,
    MatChipsModule,
    MatTooltipModule,
    TranslateModule,
    DataTable,
    LoadingSpinner,
  ],
  templateUrl: './due-list.html',
  styleUrls: ['./due-list.scss'],
})
export class DueList implements OnInit {
  @Input() embedded = false;
  private leaseService = inject(LeaseService);
  private destroyRef = inject(DestroyRef);

  leases = signal<LeaseDue[]>([]);
  summary = signal<DueSummary | null>(null);
  loading = signal(true);
  loadFailed = signal(false);
  displayedColumns = [
    'tenant_name',
    'property_name',
    'building_name',
    'unit_number',
    'monthly_rent',
    'days_overdue',
  ];

  dataSource = computed(() => new MatTableDataSource(this.leases()));

  ngOnInit() {
    this.loadDueList();
  }

  loadDueList() {
    this.loading.set(true);
    this.loadFailed.set(false);

    forkJoin({
      leases: this.leaseService.getLeasesDue(),
      summary: this.leaseService.getDueSummary(),
    })
      .pipe(
        takeUntilDestroyed(this.destroyRef),
        finalize(() => this.loading.set(false))
      )
      .subscribe({
        next: ({ leases, summary }) => {
          this.leases.set(leases ?? []);
          this.summary.set(summary ?? null);
        },
        error: (error) => {
          console.error('Error loading due list:', safeErrorMessage(error));
          this.loadFailed.set(true);
        },
      });
  }

  formatCurrency(amount: number): string {
    return new Intl.NumberFormat('en-BD', {
      style: 'currency',
      currency: 'BDT',
      minimumFractionDigits: 0,
    }).format(amount);
  }

  getOverdueColor(days: number): string {
    if (days <= 5) return 'overdue-low';
    if (days <= 15) return 'overdue-medium';
    return 'overdue-high';
  }

  getOverdueIcon(days: number): string {
    if (days <= 5) return 'warning';
    if (days <= 15) return 'report_problem';
    return 'error';
  }
}
