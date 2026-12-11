import { Component, OnInit, PLATFORM_ID, inject } from "@angular/core";
import { CommonModule, isPlatformBrowser } from "@angular/common";
import { RouterLink } from "@angular/router";
import { LucideAngularModule, Cookie, ArrowLeft } from "lucide-angular";
import { FooterComponent } from "../../components/layout/footer/footer.component";
import { LegalContentComponent } from "../../shared/components/legal/legal-content.component";
import { LEGAL_DOCUMENTS } from "../../shared/components/legal/legal-documents.data";
import { rutaInicio } from "../../shared/utils/ruta-inicio";

@Component({
  selector: "app-cookie-policy",
  standalone: true,
  imports: [
    CommonModule,
    RouterLink,
    LucideAngularModule,
    FooterComponent,
    LegalContentComponent,
  ],
  templateUrl: "./cookie-policy.component.html",
  styleUrl: "./cookie-policy.component.css",
})
export class CookiePolicyComponent implements OnInit {
  /** "Volver al inicio": panel si hay sesión, landing si no. */
  readonly inicio = rutaInicio();
  readonly CookieIcon = Cookie;
  readonly ArrowLeftIcon = ArrowLeft;
  readonly document = LEGAL_DOCUMENTS.cookies;
  readonly lastUpdated = this.document.lastUpdated;
  private readonly platformId = inject(PLATFORM_ID);

  ngOnInit(): void {
    if (isPlatformBrowser(this.platformId)) {
      window.scrollTo(0, 0);
    }
  }
}
