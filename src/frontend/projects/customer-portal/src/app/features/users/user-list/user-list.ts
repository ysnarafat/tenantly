import {
  Component,
  OnInit,
  AfterViewInit,
  ViewChild,
  inject,
  signal,
  computed,
} from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { BreakpointObserver } from '@angular/cdk/layout';
import { toSignal } from '@angular/core/rxjs-interop';
import { MatTableModule, MatTableDataSource } from '@angular/material/table';
import { MatPaginator, MatPaginatorModule } from '@angular/material/paginator';
import { MatSort, MatSortModule } from '@angular/material/sort';
import { MatCardModule } from '@angular/material/card';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatSelectModule } from '@angular/material/select';
import { MatMenuModule } from '@angular/material/menu';
import { MatDividerModule } from '@angular/material/divider';
import { MatSnackBar } from '@angular/material/snack-bar';
import { MatTooltipModule } from '@angular/material/tooltip';
import { MatDialog } from '@angular/material/dialog';
import { TranslateModule } from '@ngx-translate/core';
import { Router } from '@angular/router';
import { map } from 'rxjs/operators';
import { User } from '../../../core/services/auth.service';
import { UserService } from '../../../core/services/user.service';
import { PermissionService } from '../../../core/services/permission.service';
import { ResetPasswordDialogComponent } from '../reset-password-dialog/reset-password-dialog';
import { ConfirmDialogComponent } from '../../../shared/components/confirm-dialog/confirm-dialog';
import { safeErrorMessage } from '../../../shared/utils/error.utils';
import { notifySuccess, notifyError } from '../../../shared/utils/notify.utils';
import { actWithUndo } from '../../../shared/utils/undo-toast.utils';

type StatusFilter = 'All' | 'Active' | 'Inactive';

@Component({
  selector: 'app-user-list',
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
    MatInputModule,
    MatFormFieldModule,
    MatSelectModule,
    MatMenuModule,
    MatDividerModule,
    MatTooltipModule,
    TranslateModule,
  ],
  templateUrl: './user-list.html',
  styleUrls: ['./user-list.scss'],
})
export class UserList implements OnInit, AfterViewInit {
  private userService = inject(UserService);
  private permissionService = inject(PermissionService);
  private snackBar = inject(MatSnackBar);
  private router = inject(Router);
  private dialog = inject(MatDialog);
  private breakpointObserver = inject(BreakpointObserver);

  loading = signal(false);
  searchTerm = signal('');
  selectedRole = signal<string | null>(null);
  selectedStatus = signal<StatusFilter>('All');
  allUsers = signal<User[]>([]);
  dataSource = new MatTableDataSource<User>([]);
  displayedColumns: string[] = ['username', 'email', 'role', 'active', 'created_at', 'actions'];

  roles = ['SUPER_ADMIN', 'ORG_ADMIN', 'Admin', 'PropertyManager', 'Accountant'];

  isMobile = toSignal(
    this.breakpointObserver.observe('(max-width: 768px)').pipe(map((state) => state.matches)),
    { initialValue: false }
  );

  @ViewChild(MatPaginator) paginator!: MatPaginator;
  @ViewChild(MatSort) sort!: MatSort;

  filteredData = computed(() => {
    const search = this.searchTerm().trim().toLowerCase();
    const role = this.selectedRole();
    const status = this.selectedStatus();

    return this.allUsers().filter((user) => {
      const name = [user.first_name, user.last_name, user.username]
        .filter(Boolean)
        .join(' ')
        .toLowerCase();
      const matchesSearch =
        !search || name.includes(search) || user.email.toLowerCase().includes(search);
      const matchesRole = !role || user.role === role;
      const matchesStatus = status === 'All' || (status === 'Active' ? user.active : !user.active);
      return matchesSearch && matchesRole && matchesStatus;
    });
  });

  canPromoteUsers = computed(() => this.permissionService.canManageOrgAdmins());
  activeCount = computed(() => this.allUsers().filter((u) => u.active).length);

  ngOnInit(): void {
    this.loadUsers();
  }

  ngAfterViewInit(): void {
    this.dataSource.paginator = this.paginator;
    this.dataSource.sort = this.sort;
    this.applyFilter();
  }

  loadUsers(): void {
    this.loading.set(true);
    this.userService.getUsers(false).subscribe({
      next: (response) => {
        this.allUsers.set(response.users);
        this.applyFilter();
        this.loading.set(false);
      },
      error: (error) => {
        console.error('Error loading users:', safeErrorMessage(error));
        notifyError(this.snackBar, 'Failed to load users');
        this.loading.set(false);
      },
    });
  }

  applyFilter(): void {
    this.dataSource.data = this.filteredData();
    this.dataSource.paginator?.firstPage();
  }

  clearFilters(): void {
    this.searchTerm.set('');
    this.selectedRole.set(null);
    this.selectedStatus.set('All');
    this.applyFilter();
  }

  onSearchChange(value: string): void {
    this.searchTerm.set(value);
    this.applyFilter();
  }

  onRoleFilterChange(role: string | null): void {
    this.selectedRole.set(role);
    this.applyFilter();
  }

  onStatusFilterChange(status: StatusFilter): void {
    this.selectedStatus.set(status);
    this.applyFilter();
  }

  displayName(user: User): string {
    const full = [user.first_name, user.last_name].filter(Boolean).join(' ').trim();
    return full || user.username;
  }

  avatarInitials(user: User): string {
    const name = this.displayName(user).trim();
    const parts = name.split(/\s+/).filter(Boolean);
    if (parts.length >= 2) {
      return (parts[0][0] + parts[1][0]).toUpperCase();
    }
    return name.slice(0, 2).toUpperCase();
  }

  roleClass(role: string): string {
    switch (role) {
      case 'SUPER_ADMIN':
        return 'role-pill--super';
      case 'ORG_ADMIN':
        return 'role-pill--org';
      case 'Admin':
        return 'role-pill--admin';
      case 'PropertyManager':
        return 'role-pill--manager';
      case 'Accountant':
        return 'role-pill--accountant';
      default:
        return '';
    }
  }

  private replaceUser(id: number, updated: User): void {
    this.allUsers.update((users) => users.map((u) => (u.id === id ? updated : u)));
    this.applyFilter();
  }

  deactivateUser(user: User): void {
    const dialogRef = this.dialog.open(ConfirmDialogComponent, {
      width: '400px',
      data: {
        title: 'Deactivate user',
        message: `${user.username} will be immediately signed out and won't be able to log back in until reactivated. You can reactivate them anytime.`,
        confirmLabel: 'Deactivate',
        tone: 'warn',
      },
    });

    dialogRef.afterClosed().subscribe((confirmed) => {
      if (!confirmed) return;

      this.userService.updateUser(user.id, { active: false }).subscribe({
        next: () => {
          notifySuccess(this.snackBar, `${user.username} deactivated`);
          this.replaceUser(user.id, { ...user, active: false });
        },
        error: (err) => {
          notifyError(this.snackBar, err.error?.error || 'Failed to deactivate user');
        },
      });
    });
  }

  activateUser(user: User): void {
    const dialogRef = this.dialog.open(ConfirmDialogComponent, {
      width: '400px',
      data: {
        title: 'Activate user',
        message: `${user.username} will be able to log in again immediately.`,
        confirmLabel: 'Activate',
      },
    });

    dialogRef.afterClosed().subscribe((confirmed) => {
      if (!confirmed) return;

      this.userService.updateUser(user.id, { active: true }).subscribe({
        next: () => {
          notifySuccess(this.snackBar, `${user.username} activated`);
          this.replaceUser(user.id, { ...user, active: true });
        },
        error: (err) => {
          notifyError(this.snackBar, err.error?.error || 'Failed to activate user');
        },
      });
    });
  }

  deleteUser(user: User): void {
    const previousUsers = this.allUsers();
    this.allUsers.set(previousUsers.filter((u) => u.id !== user.id));
    this.applyFilter();

    actWithUndo(
      this.snackBar,
      `${user.username} deleted`,
      () => {
        this.userService.deleteUser(user.id).subscribe({
          error: (err) => {
            notifyError(this.snackBar, err.error?.error || 'Failed to delete user');
            this.loadUsers();
          },
        });
      },
      {
        onUndo: () => {
          this.allUsers.set(previousUsers);
          this.applyFilter();
        },
      }
    );
  }

  promoteUser(user: User): void {
    this.router.navigate(['/admin/users/promote'], { queryParams: { userId: user.id } });
  }

  resetPassword(user: User): void {
    const dialogRef = this.dialog.open(ResetPasswordDialogComponent, {
      width: '420px',
      data: { username: user.username },
    });

    dialogRef.afterClosed().subscribe((newPassword: string | null) => {
      if (!newPassword) return;

      this.userService.adminResetPassword(user.id, newPassword).subscribe({
        next: () => {
          notifySuccess(this.snackBar, `Password reset for ${user.username}`);
        },
        error: (err) => {
          notifyError(this.snackBar, err.error?.error || 'Failed to reset password');
        },
      });
    });
  }

  createUser(): void {
    this.router.navigate(['/admin/users/new']);
  }

  inviteUser(): void {
    this.router.navigate(['/admin/invitations/new']);
  }

  getRoleColor(role: string): string {
    switch (role) {
      case 'SUPER_ADMIN':
        return 'warn';
      case 'ORG_ADMIN':
        return 'accent';
      case 'Admin':
        return 'primary';
      case 'PropertyManager':
        return 'primary';
      case 'Accountant':
        return 'accent';
      default:
        return '';
    }
  }
}
