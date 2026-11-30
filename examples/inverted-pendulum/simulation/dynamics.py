"""Numerical implementation bound to PendulumControl::ControlLoop.

Downward angle convention, uniform rigid rod. See the model and guide for
assumptions. SI numerical values enter only through the native-model adapter.
"""
import math
import numpy as np
from scipy.integrate import solve_ivp
from scipy.linalg import solve_discrete_are
from scipy.signal import cont2discrete


def wrap(angle):
    return (angle + np.pi) % (2*np.pi) - np.pi


class CartPole:
    def __init__(self, p, calculations):
        self.p = p
        self.calc = calculations
        self.M, self.m, self.l = p['cartMass'], p['rodMass'], p['centerOfMass']
        self.J = self.calc['Plant::pivotInertia'](self.m, self.l)
        self.moment = self.m*self.l
        self.b, self.d, self.g = p['cartDamping'], p['pivotDamping'], p['gravity']

    def cart_terms(self, v, theta, omega):
        mass = self.calc['Plant::equivalentMass'](self.M+self.m, self.moment, self.J, theta)
        bias = self.calc['Plant::cartBias'](v, theta, omega, self.moment, self.J, self.g, self.b, self.d)
        return bias, mass

    def rhs(self, state, command, disturbance=0.):
        _, v, theta, omega, force = state
        bias, mass = self.cart_terms(v, theta, omega)
        acceleration = self.calc['Plant::linearAcceleration'](force+disturbance, bias, mass)
        angular_acceleration = self.calc['Plant::angularAcceleration'](
            acceleration, theta, omega, self.moment, self.J, self.g, self.d)
        rate = self.calc['Actuator::rate'](command, force, self.p['actuatorTimeConstant'])
        return np.array([v, acceleration, omega, angular_acceleration, rate])

    def energy(self, state):
        x, v, theta, omega, force = np.asarray(state).T
        return ((self.M+self.m)*v*v/2 + self.m*self.l*np.cos(theta)*v*omega
                + self.J*omega*omega/2 + self.m*self.g*self.l*(1-np.cos(theta)))

    def linearization(self):
        ml = self.m*self.l
        D = self.M+self.m-ml*ml/self.J
        A = np.zeros((4,4)); A[0,1] = A[2,3] = 1
        A[1,1] = -self.b/D
        A[1,2] = ml*ml*self.g/(self.J*D)
        A[1,3] = -ml*self.d/(self.J*D)
        A[3,1] = ml*A[1,1]/self.J
        A[3,2] = (ml*A[1,2]+ml*self.g)/self.J
        A[3,3] = (ml*A[1,3]-self.d)/self.J
        B = np.array([[0.], [1/D], [0.], [ml/(self.J*D)]])
        return A, B

    def augmented_linearization(self):
        A, B = self.linearization()
        tau = self.p['actuatorTimeConstant']
        augmented = np.zeros((5, 5))
        augmented[:4, :4], augmented[:4, 4:], augmented[4, 4] = A, B, -1/tau
        command = np.zeros((5, 1))
        command[4, 0] = 1/tau
        return augmented, command

    def sampled_linearization(self):
        A, B = self.augmented_linearization()
        discrete_a, discrete_b, *_ = cont2discrete((A, B, np.eye(5), np.zeros((5, 1))), self.p['samplePeriod'])
        return discrete_a, discrete_b

    def gain(self):
        p = self.p
        A, B = self.sampled_linearization()
        Q = np.diag([p[n] for n in ('positionWeight','velocityWeight','angleWeight','angularVelocityWeight',
                                    'appliedForceWeight')])
        R = np.array([[p['forceWeight']]])
        P = solve_discrete_are(A, B, Q, R)
        return np.linalg.solve(R+B.T@P@B, B.T@P@A).ravel()


class Controller:
    def __init__(self, plant, initial):
        self.plant, self.p, self.K = plant, plant.p, plant.gain()
        self.previous = initial[[0,2]].copy()
        self.velocity = initial[[1,3]].copy()
        self.mode = 0  # 0 energy swing-up, 1 balance, 2 disabled (latched).
        self.force_estimate = initial[4]
        self.force_fraction = -math.expm1(-self.p['samplePeriod']/self.p['actuatorTimeConstant'])

    def advance_force_estimate(self, limited_command):
        self.force_estimate += self.force_fraction*(limited_command-self.force_estimate)

    def sample(self, t, state, valid):
        p, plant = self.p, self.plant
        law = plant.calc
        resolution = np.array([p['positionResolution'], p['angleResolution']])
        measured = np.round(state[[0,2]]/resolution)*resolution
        dt = p['samplePeriod']
        if t > 0:
            self.velocity += dt/(p['estimatorTimeConstant']+dt)*((measured-self.previous)/dt-self.velocity)
        self.previous = measured
        x, theta = measured; v, omega = self.velocity
        error = wrap(theta-np.pi)
        capture = law['Controller::capture'](error, omega, p['captureAngle'], p['captureSpeed'])
        release = law['Controller::release'](error, p['releaseAngle'])
        self.mode = law['Controller::updateMode'](self.mode, valid, capture, release)
        if self.mode == 2: return 0.
        if self.mode == 1:
            command = law['Controller::balance'](x, v, error, omega, self.force_estimate, *self.K)
        elif law['Controller::kickActive'](t, p['kickDuration']):
            command = p['kickForce']
        else:
            desired_acceleration = law['Controller::swingUp'](
                theta, omega, x, v, plant.J, plant.moment, plant.g,
                p['energyGain'], p['centeringGain'], p['velocityGain'])
            command = law['Controller::swingForce'](desired_acceleration, *plant.cart_terms(v, theta, omega))
        return float(command)


def simulate(p, calculations, scenario, step_scale=1.):
    plant = CartPole(p, calculations)
    state = np.array([p['initialPosition'],p['initialVelocity'],p['initialAngle'],p['initialAngularVelocity'],0.])
    controller = Controller(plant, state)
    dt, horizon = p['samplePeriod'], p['horizon']
    def rail(t, y): return p['railHalfTravel']-abs(y[0])
    rail.terminal, rail.direction = True, -1
    rows, completed = [], True
    for index in range(round(horizon/dt)+1):
        t = index*dt
        valid = scenario != 'sensorLoss' or t < p['sensorFaultTime']
        demand = controller.sample(t,state,valid)
        command = float(np.clip(demand,-p['forceLimit'],p['forceLimit']))
        disturbance = (p['disturbanceForce'] if scenario == 'disturbance' and
                       p['disturbanceStart'] <= t < p['disturbanceStart']+p['disturbanceDuration'] else 0.)
        rows.append([t,*state,command,controller.mode,disturbance,demand])
        if index == round(horizon/dt): break
        controller.advance_force_estimate(command)
        sol = solve_ivp(lambda t,y: plant.rhs(y,command,disturbance), (t,t+dt), state,
                        method='RK45', rtol=p['relativeTolerance'], atol=p['absoluteTolerance'],
                        max_step=dt*step_scale, events=rail)
        if not sol.success: raise RuntimeError(sol.message)
        state = sol.y[:,-1]
        if sol.status == 1:
            rows.append([sol.t[-1],*state,command,controller.mode,disturbance,demand])
            completed = False
            break
    return np.array(rows), completed, controller.K
