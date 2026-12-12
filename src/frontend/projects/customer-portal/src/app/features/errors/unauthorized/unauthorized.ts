import { Component, inject } from '@angular/core';
import { Location } from '@angular/common';
import { RouterLink } from '@angular/router';
import { MatIconModule } from '@angular/material/icon';
import { TranslateModule } from '@ngx-translate/core';
import { AuthService } from '../../../core/services/auth.service';
import { PublicHeader } from '../../../shared/public-layout/public-header';
import { PublicFooter } from '../../../shared/public-layout/public-footer';

@Component({
  selector: 'app-unauthorized',
  standalone: true,
  imports: [RouterLink, MatIconModule, TranslateModule, PublicHeader, PublicFooter],
  templateUrl: './unauthorized.html',
  styleUrls: ['./unauthorized.scss'],
})
export class Unauthorized {
  private location = inject(Location);
  private authService = inject(AuthService);

  readonly authenticated = this.authService.isAuthenticated();

  goBack(): void {
    this.location.back();
  }
}
