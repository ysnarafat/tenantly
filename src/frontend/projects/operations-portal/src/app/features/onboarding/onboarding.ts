import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { OperationsStore } from '../../operations-store';
import { OnboardingState } from './onboarding-state';

@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'ops-onboarding',
  imports: [FormsModule],
  templateUrl: './onboarding.html',
})
export class OnboardingComponent {
  readonly vm = inject(OperationsStore);
  readonly onboardingFeature = inject(OnboardingState);
}
