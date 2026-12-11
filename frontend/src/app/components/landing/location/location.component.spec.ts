import { ComponentFixture, TestBed } from "@angular/core/testing";

import { LocationComponent } from "./location.component";

describe("LocationComponent", () => {
  let component: LocationComponent;
  let fixture: ComponentFixture<LocationComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [LocationComponent],
    }).compileComponents();

    fixture = TestBed.createComponent(LocationComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it("should create", () => {
    expect(component).toBeTruthy();
  });

  it("should embed and link the San Francisco Google Maps location", () => {
    // Arrange
    const el: HTMLElement = fixture.nativeElement;

    // Act
    const iframe = el.querySelector("iframe");
    const mapsLink = el.querySelector<HTMLAnchorElement>("a.maps-btn");

    // Assert
    expect(iframe?.getAttribute("src")).toContain("-31.7019454");
    expect(iframe?.getAttribute("src")).toContain("-64.4391526");
    expect(iframe?.getAttribute("src")).toContain(
      "0x942d513850f90215%3A0x1c96ec424b017294",
    );
    expect(mapsLink?.getAttribute("href")).toContain(
      "0x942d513850f90215:0x1c96ec424b017294",
    );
  });
});
