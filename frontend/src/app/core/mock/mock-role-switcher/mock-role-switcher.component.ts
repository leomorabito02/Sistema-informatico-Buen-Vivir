import { Component, inject } from "@angular/core";
import { CommonModule } from "@angular/common";
import { Router } from "@angular/router";
import { MockAuthService, MockRoleKey } from "../mock-auth.state";

@Component({
  selector: "app-mock-role-switcher",
  standalone: true,
  imports: [CommonModule],
  templateUrl: "./mock-role-switcher.component.html",
  styleUrl: "./mock-role-switcher.component.css",
})
export class MockRoleSwitcherComponent {
  readonly mockAuth = inject(MockAuthService);
  private readonly router = inject(Router);

  expanded = false;

  toggle(): void {
    this.expanded = !this.expanded;
  }

  selectRole(key: MockRoleKey): void {
    this.mockAuth.selectRole(key);
  }

  goToDashboard(): void {
    this.mockAuth.ensureLocalAuthFlag();
    void this.router.navigateByUrl("/dashboard");
    this.expanded = false;
  }
}
