import { ComponentFixture, TestBed } from "@angular/core/testing";
import { Router } from "@angular/router";
import { PushBannerStackComponent } from "./push-banner-stack.component";
import { InAppNotificationService } from "../../../services/in-app-notification.service";
import { NotificationsService } from "../../../services/notifications.service";

describe("PushBannerStackComponent", () => {
  let fixture: ComponentFixture<PushBannerStackComponent>;
  let component: PushBannerStackComponent;
  let inAppService: InAppNotificationService;
  let routerSpy: jasmine.SpyObj<Router>;
  let notificationsSpy: jasmine.SpyObj<NotificationsService>;

  beforeEach(async () => {
    routerSpy = jasmine.createSpyObj("Router", ["navigateByUrl"]);
    routerSpy.navigateByUrl.and.resolveTo(true);

    notificationsSpy = jasmine.createSpyObj("NotificationsService", [
      "markAsRead",
      "refreshUnread",
    ]);
    notificationsSpy.markAsRead.and.resolveTo();
    notificationsSpy.refreshUnread.and.resolveTo(0);

    await TestBed.configureTestingModule({
      imports: [PushBannerStackComponent],
      providers: [
        InAppNotificationService,
        { provide: Router, useValue: routerSpy },
        { provide: NotificationsService, useValue: notificationsSpy },
      ],
    }).compileComponents();

    inAppService = TestBed.inject(InAppNotificationService);
    fixture = TestBed.createComponent(PushBannerStackComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  afterEach(() => {
    inAppService.clearAll();
  });

  it("should render slide-down banner when a push notification arrives", () => {
    // Arrange
    inAppService.push({
      title: "Inscripción aprobada",
      message: "Ya estás inscripto al taller de carpintería.",
      variant: "education",
      source: "push",
      durationMs: 0,
    });

    // Act
    fixture.detectChanges();

    // Assert
    const card = fixture.nativeElement.querySelector(".push-banner-card");
    expect(card).toBeTruthy();
    expect(card.textContent).toContain("Inscripción aprobada");
    expect(card.getAttribute("data-variant")).toBe("education");
    expect(card.getAttribute("role")).toBe("status");
  });

  it("should use assertive alert role for error notifications", () => {
    // Arrange
    inAppService.pushError("Error de red", "No pudimos guardar los cambios.", {
      durationMs: 0,
    });

    // Act
    fixture.detectChanges();

    // Assert
    const card = fixture.nativeElement.querySelector(".push-banner-card");
    expect(card.getAttribute("role")).toBe("alert");
    expect(card.getAttribute("aria-live")).toBe("assertive");
  });

  it("should mark notification as read and navigate on click", () => {
    // Arrange
    inAppService.push({
      recipientId: "rcp-99",
      title: "Nueva oferta",
      message: "Revisá la vacante disponible.",
      variant: "labor",
      source: "push",
      actionUrl: "/dashboard/ofertas",
      durationMs: 0,
    });
    fixture.detectChanges();

    // Act
    const card: HTMLElement =
      fixture.nativeElement.querySelector(".push-banner-card");
    card.click();

    // Assert
    expect(notificationsSpy.markAsRead).toHaveBeenCalledWith("rcp-99");
    expect(routerSpy.navigateByUrl).toHaveBeenCalledWith("/dashboard/ofertas");
    expect(inAppService.notifications()).toHaveSize(0);
  });

  it("should dismiss notification on upward swipe gesture", () => {
    // Arrange
    inAppService.push({
      title: "Recordatorio",
      message: "Clase a las 18 hs.",
      variant: "calendar",
      source: "push",
      durationMs: 0,
    });
    fixture.detectChanges();
    const item = inAppService.notifications()[0];

    // Act
    component.onPointerDown(
      item,
      new PointerEvent("pointerdown", { pointerId: 1, clientY: 120 }),
    );
    component.onPointerMove(
      item,
      new PointerEvent("pointermove", { pointerId: 1, clientY: 60 }),
    );
    component.onPointerEnd(
      item,
      new PointerEvent("pointerup", { pointerId: 1, clientY: 60 }),
    );

    // Assert
    expect(inAppService.notifications()).toHaveSize(0);
  });

  it("should show only one banner on mobile viewport and display overflow count", () => {
    // Arrange
    component.isMobile.set(true);
    inAppService.push({
      title: "Aviso 1",
      message: "Primero",
      durationMs: 0,
    });
    inAppService.push({
      title: "Aviso 2",
      message: "Segundo",
      durationMs: 0,
    });

    // Act
    fixture.detectChanges();

    // Assert
    const cards = fixture.nativeElement.querySelectorAll(".push-banner-card");
    const overflow = fixture.nativeElement.querySelector(
      ".push-banner-overflow",
    );
    expect(cards).toHaveSize(1);
    expect(overflow?.textContent).toContain("+1");
  });

  it("should dismiss latest banner on Escape key", () => {
    // Arrange
    inAppService.push({
      title: "Aviso",
      message: "Detalle",
      durationMs: 0,
    });
    fixture.detectChanges();

    // Act
    component.onEscapeKey();

    // Assert
    expect(inAppService.notifications()).toHaveSize(0);
  });
});
