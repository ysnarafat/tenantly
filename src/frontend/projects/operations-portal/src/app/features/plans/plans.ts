import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { OperationsStore } from '../../operations-store';
import { PlansState } from './plans-state';

@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'ops-plans',
  imports: [FormsModule],
  templateUrl: './plans.html',
})
export class PlansComponent {
  readonly vm = inject(OperationsStore);
  readonly plansFeature = inject(PlansState);
}
