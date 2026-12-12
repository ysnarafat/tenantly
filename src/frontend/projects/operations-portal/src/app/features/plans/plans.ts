import { Component, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { OperationsStore } from '../../operations-store';

@Component({
  selector: 'ops-plans',
  imports: [FormsModule],
  templateUrl: './plans.html',
})
export class PlansComponent {
  readonly vm = inject(OperationsStore);
}
