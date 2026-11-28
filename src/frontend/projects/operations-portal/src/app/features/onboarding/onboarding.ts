import { Component, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { OperationsStore } from '../../operations-store';

@Component({
  selector: 'ops-onboarding',
  imports: [FormsModule],
  templateUrl: './onboarding.html',
})
export class OnboardingComponent {
  readonly vm = inject(OperationsStore);
}
