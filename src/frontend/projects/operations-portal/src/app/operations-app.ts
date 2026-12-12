import { ChangeDetectionStrategy, Component, OnInit, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { OperationsStore } from './operations-store';
import { PlansComponent } from './features/plans/plans';
import { CustomersComponent } from './features/customers/customers';
import { OnboardingComponent } from './features/onboarding/onboarding';
import { SupportComponent } from './features/support/support';
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'ops-root',
  imports: [FormsModule, PlansComponent, CustomersComponent, OnboardingComponent, SupportComponent],
  templateUrl: './operations-app.html',
})
export class OperationsApp implements OnInit {
  readonly vm = inject(OperationsStore);
  ngOnInit(): void {
    this.vm.initialize();
  }
}
