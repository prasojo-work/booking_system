export type Station = {
  id: string;
  code: string;
  name: string;
  city: string;
};

export type StationRef = {
  code: string;
  name: string;
  city: string;
};

export type TrainRef = {
  code: string;
  name: string;
  class: TrainClass;
};

export type TrainClass = "executive" | "business" | "economy";

export type Schedule = {
  id: string;
  departure_at: string;
  arrival_at: string;
  duration_minutes: number;
  price: number;
  train: TrainRef;
  origin: StationRef;
  destination: StationRef;
  available_seats: number;
  total_seats: number;
};

export type SeatStatus = "available" | "held" | "booked";

export type Seat = {
  id: string;
  number: string;
  row: number;
  col: number;
  position: "window" | "aisle" | "middle";
  status: SeatStatus;
  hold_expires_at?: string;
};

export type Coach = {
  id: string;
  code: string;
  class: TrainClass;
  rows: number;
  cols: number;
  aisle_after: number;
  seats: Seat[];
};

export type SeatMap = {
  schedule: Schedule;
  coaches: Coach[];
  summary: {
    available: number;
    held: number;
    booked: number;
    total: number;
  };
};

export type User = {
  id: string;
  name: string;
  email: string;
  created_at: string;
};

export type AuthResult = {
  token: string;
  user: User;
};

export type Passenger = {
  name: string;
  id_number: string;
};

export type BookingStatus = "pending" | "paid" | "cancelled" | "expired";

export type BookingSchedule = {
  id: string;
  departure_at: string;
  arrival_at: string;
  duration_minutes: number;
  price: number;
  train: TrainRef;
  origin: StationRef;
  destination: StationRef;
};

export type BookingSeat = {
  id: string;
  number: string;
  row: number;
  col: number;
  coach: string;
  class: TrainClass;
};

export type Payment = {
  id: string;
  provider: "mock" | "xendit";
  status: "pending" | "paid" | "expired" | "failed" | "refunded";
  provider_ref: string;
  invoice_url: string;
  amount: number;
  paid_at?: string;
};

export type TicketSummary = {
  code: string;
  issued_at: string;
  qr_url: string;
};

export type Booking = {
  id: string;
  code: string;
  status: BookingStatus;
  total_price: number;
  expires_at: string;
  created_at: string;
  schedule: BookingSchedule;
  seat: BookingSeat;
  passenger: Passenger;
  payment?: Payment;
  ticket?: TicketSummary;
};

export type PaymentDTO = {
  id: string;
  provider: "mock" | "xendit";
  status: string;
  provider_ref: string;
  invoice_url: string;
  amount: number;
  expires_at: string;
  paid_at?: string;
};

export type Ticket = {
  code: string;
  issued_at: string;
  qr_url: string;
  valid: boolean;
  invalidated_at?: string;
  booking_code: string;
  booking_status: BookingStatus;
  total_price: number;
  departure_at: string;
  arrival_at: string;
  passenger: Passenger;
  seat: { number: string; coach: string; class: TrainClass };
  train: TrainRef;
  origin: StationRef;
  destination: StationRef;
  qr_payload: string;
};

export type ListMeta = {
  count?: number;
  date?: string;
  timezone?: string;
};
